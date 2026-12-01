package daemon

import (
	"math"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestTailscaleServeRejectsOutOfRangeWirePorts(t *testing.T) {
	ctx := t.Context()
	service := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(service.Close)
	for _, port := range []uint32{0, 65536, 65536 + 443, math.MaxUint32} {
		_, err := service.SetTailscaleServe(ctx, &SetTailscaleServeRequest{
			EndpointTag: "ts",
			Rule:        &TailscaleServeRule{Mode: TailscaleServeRule_HTTPS, Port: port, Target: "http://127.0.0.1:3000"},
		})
		require.Equalf(t, codes.InvalidArgument, status.Code(err), "set port %d", port)
		_, err = service.RemoveTailscaleServe(ctx, &RemoveTailscaleServeRequest{EndpointTag: "ts", Port: port})
		require.Equalf(t, codes.InvalidArgument, status.Code(err), "remove port %d", port)
	}
}
