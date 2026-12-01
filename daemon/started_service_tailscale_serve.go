package daemon

import (
	"context"
	"errors"
	"math"
	"os"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (s *StartedService) tailscaleServeEndpoint(ctx context.Context, tag string) (adapter.TailscaleServeEndpoint, error) {
	if tag == "" {
		return nil, status.Error(codes.InvalidArgument, "missing Tailscale endpoint tag")
	}
	instance, err := s.WaitStartedInstance(ctx)
	if errors.Is(err, os.ErrInvalid) {
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	} else if err != nil {
		return nil, err
	}
	endpoint, err := resolveTailscaleEndpoint(instance, tag)
	if err != nil {
		return nil, err
	}
	provider, loaded := endpoint.(adapter.TailscaleServeEndpoint)
	if !loaded {
		return nil, status.Error(codes.FailedPrecondition, "endpoint does not support Tailscale Serve: "+tag)
	}
	return provider, nil
}

func tailscaleServeError(err error) error {
	switch {
	case errors.Is(err, os.ErrInvalid):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, os.ErrNotExist):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, os.ErrExist):
		return status.Error(codes.FailedPrecondition, err.Error())
	default:
		return err
	}
}

func (s *StartedService) ListTailscaleServe(ctx context.Context, request *ListTailscaleServeRequest) (*ListTailscaleServeResponse, error) {
	endpoint, err := s.tailscaleServeEndpoint(ctx, request.GetEndpointTag())
	if err != nil {
		return nil, err
	}
	rules, err := endpoint.ListTailscaleServe(ctx)
	if err != nil {
		return nil, tailscaleServeError(err)
	}
	return &ListTailscaleServeResponse{Rules: common.Map(rules, tailscaleServeRuleToProto)}, nil
}

func tailscaleServeRuleToProto(rule option.TailscaleServeRule) *TailscaleServeRule {
	message := &TailscaleServeRule{Path: rule.Path}
	switch {
	case rule.HTTP != 0:
		message.Mode, message.Port, message.Target = TailscaleServeRule_HTTP, uint32(rule.HTTP), rule.Proxy
	case rule.HTTPS != 0:
		message.Mode, message.Port, message.Target = TailscaleServeRule_HTTPS, uint32(rule.HTTPS), rule.Proxy
	case rule.TCP != 0:
		message.Mode, message.Port, message.Target = TailscaleServeRule_TCP, uint32(rule.TCP), rule.Forward
	case rule.TLSTerminatedTCP != 0:
		message.Mode, message.Port, message.Target = TailscaleServeRule_TLS_TERMINATED_TCP, uint32(rule.TLSTerminatedTCP), rule.Forward
	}
	return message
}

func (s *StartedService) SetTailscaleServe(ctx context.Context, request *SetTailscaleServeRequest) (*emptypb.Empty, error) {
	message := request.GetRule()
	if message == nil {
		return nil, status.Error(codes.InvalidArgument, "missing Tailscale Serve rule")
	}
	if message.Port == 0 || message.Port > math.MaxUint16 {
		return nil, status.Error(codes.InvalidArgument, "Serve port must be between 1 and 65535")
	}
	port := uint16(message.Port)
	rule := option.TailscaleServeRule{Path: message.Path}
	switch message.Mode {
	case TailscaleServeRule_HTTP:
		rule.HTTP, rule.Proxy = port, message.Target
	case TailscaleServeRule_HTTPS:
		rule.HTTPS, rule.Proxy = port, message.Target
	case TailscaleServeRule_TCP:
		rule.TCP, rule.Forward = port, message.Target
	case TailscaleServeRule_TLS_TERMINATED_TCP:
		rule.TLSTerminatedTCP, rule.Forward = port, message.Target
	default:
		return nil, status.Error(codes.InvalidArgument, "invalid Tailscale Serve mode")
	}
	endpoint, err := s.tailscaleServeEndpoint(ctx, request.GetEndpointTag())
	if err != nil {
		return nil, err
	}
	err = endpoint.SetTailscaleServe(ctx, rule)
	if err != nil {
		return nil, tailscaleServeError(err)
	}
	return &emptypb.Empty{}, nil
}

func (s *StartedService) RemoveTailscaleServe(ctx context.Context, request *RemoveTailscaleServeRequest) (*emptypb.Empty, error) {
	if request.GetPort() == 0 || request.GetPort() > math.MaxUint16 {
		return nil, status.Error(codes.InvalidArgument, "Serve port must be between 1 and 65535")
	}
	endpoint, err := s.tailscaleServeEndpoint(ctx, request.GetEndpointTag())
	if err != nil {
		return nil, err
	}
	err = endpoint.RemoveTailscaleServe(ctx, uint16(request.Port), request.Path)
	if err != nil {
		return nil, tailscaleServeError(err)
	}
	return &emptypb.Empty{}, nil
}

func (*StartedService) mustEmbedUnimplementedTailscaleServeServiceServer() {}
