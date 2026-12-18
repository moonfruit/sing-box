package daemon

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/gofrs/uuid/v5"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func TestBuildConnectionProtoUsesSniffHost(t *testing.T) {
	metadata := &trafficcontrol.TrackerMetadata{
		Metadata: adapter.InboundContext{
			SniffHost: "sniff.example.com",
		},
		Upload:   new(atomic.Int64),
		Download: new(atomic.Int64),
	}

	connection := buildConnectionProto(metadata)
	require.Equal(t, "sniff.example.com", connection.Domain)
	require.Equal(t, "sniff.example.com", connection.GetSniffHost())
}

func TestBuildConnectionProtoKeepsSniffHostSeparateFromDomain(t *testing.T) {
	metadata := &trafficcontrol.TrackerMetadata{
		Metadata: adapter.InboundContext{
			Destination: M.ParseSocksaddr("destination.example.com:443"),
			SniffHost:   "sniff.example.com",
		},
		Upload:   new(atomic.Int64),
		Download: new(atomic.Int64),
	}

	connection := buildConnectionProto(metadata)
	require.Equal(t, "destination.example.com", connection.Domain)
	require.Equal(t, "sniff.example.com", connection.GetSniffHost())
}

type logTestOutbound struct{ adapter.Outbound }

func (logTestOutbound) Tag() string  { return "direct" }
func (logTestOutbound) Type() string { return "direct" }

func TestConnectionLogMetadata(t *testing.T) {
	for _, id := range []uint32{0, 4294967295} {
		ctx := log.ContextWithID(context.Background(), log.ID{ID: id, CreatedAt: time.UnixMilli(123456)})
		manager := trafficcontrol.NewManager()
		flow := manager.RoutedFlow(ctx, adapter.InboundContext{OutboundChain: []adapter.Outbound{logTestOutbound{}}}, nil, nil)
		tracker := flow.(trafficcontrol.Tracker)
		conn := buildConnectionProto(tracker.Metadata())
		require.NotNil(t, conn.LogId)
		require.Equal(t, id, conn.GetLogId())
		require.Equal(t, int64(123456), conn.GetLogCreatedAt())
		require.Nil(t, conn.SniffHost)
		require.NotEmpty(t, conn.Id)
	}
	conn := buildConnectionProto(&trafficcontrol.TrackerMetadata{Upload: new(atomic.Int64), Download: new(atomic.Int64)})
	require.Nil(t, conn.LogId)
	require.Nil(t, conn.LogCreatedAt)
}

func TestConnectionProtoOptionalFieldsRoundTrip(t *testing.T) {
	for _, conn := range []*Connection{
		{},
		{SniffHost: proto.String(""), LogId: proto.Uint32(0), LogCreatedAt: proto.Int64(0)},
	} {
		data, err := proto.Marshal(conn)
		require.NoError(t, err)
		var decoded Connection
		require.NoError(t, proto.Unmarshal(data, &decoded))
		require.Equal(t, conn.SniffHost, decoded.SniffHost)
		require.Equal(t, conn.LogId, decoded.LogId)
		require.Equal(t, conn.LogCreatedAt, decoded.LogCreatedAt)
	}
}

type logTestPacketConn struct{ N.PacketConn }

func TestConnectionSnapshotLogIDAndCounterBaseline(t *testing.T) {
	ctx := log.ContextWithID(context.Background(), log.ID{ID: 42, CreatedAt: time.UnixMilli(1)})
	manager := trafficcontrol.NewManager()
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{logTestOutbound{}}}
	tcp := manager.RoutedConnection(ctx, left, metadata, nil, nil).(trafficcontrol.Tracker)
	udp := manager.RoutedPacketConnection(ctx, logTestPacketConn{}, metadata, nil, nil).(trafficcontrol.Tracker)
	service := new(StartedService)
	snapshots := make(map[uuid.UUID]connectionSnapshot)
	tcp.Metadata().Download.Store(1024)
	udp.Metadata().Upload.Store(2048)
	initial := service.buildInitialConnectionState(manager, snapshots)
	require.Len(t, initial, 2)
	for _, event := range initial {
		require.Equal(t, uint32(42), event.Connection.GetLogId())
		snapshot := snapshots[uuid.FromStringOrNil(event.Id)]
		require.Equal(t, event.Connection.DownlinkTotal, snapshot.downlink)
		require.Equal(t, event.Connection.UplinkTotal, snapshot.uplink)
	}
	tcp.Metadata().Download.Add(7)
	udp.Metadata().Upload.Add(11)
	updates := service.buildTrafficUpdates(manager, snapshots)
	require.Len(t, updates, 2)
	require.Equal(t, int64(7), updates[0].DownlinkDelta+updates[1].DownlinkDelta)
	require.Equal(t, int64(11), updates[0].UplinkDelta+updates[1].UplinkDelta)
	require.NoError(t, tcp.Close())
	closed := service.buildTrafficUpdates(manager, snapshots)
	for _, event := range closed {
		if event.Id == tcp.Metadata().ID.String() {
			require.Equal(t, ConnectionEventType_CONNECTION_EVENT_CLOSED, event.Type)
			require.Equal(t, uint32(42), event.Connection.GetLogId())
			require.Equal(t, int64(1031), event.Connection.DownlinkTotal)
			return
		}
	}
	t.Fatal("no closed tracker")
}
