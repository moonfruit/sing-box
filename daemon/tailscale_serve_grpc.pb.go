package daemon

import (
	context "context"

	grpc "google.golang.org/grpc"
	codes "google.golang.org/grpc/codes"
	status "google.golang.org/grpc/status"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

// This is a compile-time assertion to ensure that this generated file
// is compatible with the grpc package it is being compiled against.
// Requires gRPC-Go v1.64.0 or later.
const _ = grpc.SupportPackageIsVersion9

const (
	TailscaleServeService_ListTailscaleServe_FullMethodName   = "/daemon.tailscale_serve.TailscaleServeService/ListTailscaleServe"
	TailscaleServeService_SetTailscaleServe_FullMethodName    = "/daemon.tailscale_serve.TailscaleServeService/SetTailscaleServe"
	TailscaleServeService_RemoveTailscaleServe_FullMethodName = "/daemon.tailscale_serve.TailscaleServeService/RemoveTailscaleServe"
)

// TailscaleServeServiceClient is the client API for TailscaleServeService service.
//
// For semantics around ctx use and closing/ending streaming RPCs, please refer to https://pkg.go.dev/google.golang.org/grpc/?tab=doc#ClientConn.NewStream.
type TailscaleServeServiceClient interface {
	ListTailscaleServe(ctx context.Context, in *ListTailscaleServeRequest, opts ...grpc.CallOption) (*ListTailscaleServeResponse, error)
	SetTailscaleServe(ctx context.Context, in *SetTailscaleServeRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
	RemoveTailscaleServe(ctx context.Context, in *RemoveTailscaleServeRequest, opts ...grpc.CallOption) (*emptypb.Empty, error)
}

type tailscaleServeServiceClient struct {
	cc grpc.ClientConnInterface
}

func NewTailscaleServeServiceClient(cc grpc.ClientConnInterface) TailscaleServeServiceClient {
	return &tailscaleServeServiceClient{cc}
}

func (c *tailscaleServeServiceClient) ListTailscaleServe(ctx context.Context, in *ListTailscaleServeRequest, opts ...grpc.CallOption) (*ListTailscaleServeResponse, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(ListTailscaleServeResponse)
	err := c.cc.Invoke(ctx, TailscaleServeService_ListTailscaleServe_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *tailscaleServeServiceClient) SetTailscaleServe(ctx context.Context, in *SetTailscaleServeRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, TailscaleServeService_SetTailscaleServe_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (c *tailscaleServeServiceClient) RemoveTailscaleServe(ctx context.Context, in *RemoveTailscaleServeRequest, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	cOpts := append([]grpc.CallOption{grpc.StaticMethod()}, opts...)
	out := new(emptypb.Empty)
	err := c.cc.Invoke(ctx, TailscaleServeService_RemoveTailscaleServe_FullMethodName, in, out, cOpts...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// TailscaleServeServiceServer is the server API for TailscaleServeService service.
// All implementations must embed UnimplementedTailscaleServeServiceServer
// for forward compatibility.
type TailscaleServeServiceServer interface {
	ListTailscaleServe(context.Context, *ListTailscaleServeRequest) (*ListTailscaleServeResponse, error)
	SetTailscaleServe(context.Context, *SetTailscaleServeRequest) (*emptypb.Empty, error)
	RemoveTailscaleServe(context.Context, *RemoveTailscaleServeRequest) (*emptypb.Empty, error)
	mustEmbedUnimplementedTailscaleServeServiceServer()
}

// UnimplementedTailscaleServeServiceServer must be embedded to have
// forward compatible implementations.
//
// NOTE: this should be embedded by value instead of pointer to avoid a nil
// pointer dereference when methods are called.
type UnimplementedTailscaleServeServiceServer struct{}

func (UnimplementedTailscaleServeServiceServer) ListTailscaleServe(context.Context, *ListTailscaleServeRequest) (*ListTailscaleServeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "method ListTailscaleServe not implemented")
}

func (UnimplementedTailscaleServeServiceServer) SetTailscaleServe(context.Context, *SetTailscaleServeRequest) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method SetTailscaleServe not implemented")
}

func (UnimplementedTailscaleServeServiceServer) RemoveTailscaleServe(context.Context, *RemoveTailscaleServeRequest) (*emptypb.Empty, error) {
	return nil, status.Error(codes.Unimplemented, "method RemoveTailscaleServe not implemented")
}

func (UnimplementedTailscaleServeServiceServer) mustEmbedUnimplementedTailscaleServeServiceServer() {}

func (UnimplementedTailscaleServeServiceServer) testEmbeddedByValue() {}

// UnsafeTailscaleServeServiceServer may be embedded to opt out of forward compatibility for this service.
// Use of this interface is not recommended, as added methods to TailscaleServeServiceServer will
// result in compilation errors.
type UnsafeTailscaleServeServiceServer interface {
	mustEmbedUnimplementedTailscaleServeServiceServer()
}

func RegisterTailscaleServeServiceServer(s grpc.ServiceRegistrar, srv TailscaleServeServiceServer) {
	// If the following call panics, it indicates UnimplementedTailscaleServeServiceServer was
	// embedded by pointer and is nil.  This will cause panics if an
	// unimplemented method is ever invoked, so we test this at initialization
	// time to prevent it from happening at runtime later due to I/O.
	if t, ok := srv.(interface{ testEmbeddedByValue() }); ok {
		t.testEmbeddedByValue()
	}
	s.RegisterService(&TailscaleServeService_ServiceDesc, srv)
}

func _TailscaleServeService_ListTailscaleServe_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(ListTailscaleServeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TailscaleServeServiceServer).ListTailscaleServe(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: TailscaleServeService_ListTailscaleServe_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TailscaleServeServiceServer).ListTailscaleServe(ctx, req.(*ListTailscaleServeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _TailscaleServeService_SetTailscaleServe_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(SetTailscaleServeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TailscaleServeServiceServer).SetTailscaleServe(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: TailscaleServeService_SetTailscaleServe_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TailscaleServeServiceServer).SetTailscaleServe(ctx, req.(*SetTailscaleServeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

func _TailscaleServeService_RemoveTailscaleServe_Handler(srv interface{}, ctx context.Context, dec func(interface{}) error, interceptor grpc.UnaryServerInterceptor) (interface{}, error) {
	in := new(RemoveTailscaleServeRequest)
	if err := dec(in); err != nil {
		return nil, err
	}
	if interceptor == nil {
		return srv.(TailscaleServeServiceServer).RemoveTailscaleServe(ctx, in)
	}
	info := &grpc.UnaryServerInfo{
		Server:     srv,
		FullMethod: TailscaleServeService_RemoveTailscaleServe_FullMethodName,
	}
	handler := func(ctx context.Context, req interface{}) (interface{}, error) {
		return srv.(TailscaleServeServiceServer).RemoveTailscaleServe(ctx, req.(*RemoveTailscaleServeRequest))
	}
	return interceptor(ctx, in, info, handler)
}

// TailscaleServeService_ServiceDesc is the grpc.ServiceDesc for TailscaleServeService service.
// It's only intended for direct use with grpc.RegisterService,
// and not to be introspected or modified (even as a copy)
var TailscaleServeService_ServiceDesc = grpc.ServiceDesc{
	ServiceName: "daemon.tailscale_serve.TailscaleServeService",
	HandlerType: (*TailscaleServeServiceServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "ListTailscaleServe",
			Handler:    _TailscaleServeService_ListTailscaleServe_Handler,
		},
		{
			MethodName: "SetTailscaleServe",
			Handler:    _TailscaleServeService_SetTailscaleServe_Handler,
		},
		{
			MethodName: "RemoveTailscaleServe",
			Handler:    _TailscaleServeService_RemoveTailscaleServe_Handler,
		},
	},
	Streams:  []grpc.StreamDesc{},
	Metadata: "daemon/tailscale_serve.proto",
}
