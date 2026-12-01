package daemon

import (
	reflect "reflect"
	sync "sync"
	unsafe "unsafe"

	protoreflect "google.golang.org/protobuf/reflect/protoreflect"
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

const (
	// Verify that this generated code is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(20 - protoimpl.MinVersion)
	// Verify that runtime/protoimpl is sufficiently up-to-date.
	_ = protoimpl.EnforceVersion(protoimpl.MaxVersion - 20)
)

type TailscaleServeRule_Mode int32

const (
	TailscaleServeRule_UNSPECIFIED        TailscaleServeRule_Mode = 0
	TailscaleServeRule_HTTP               TailscaleServeRule_Mode = 1
	TailscaleServeRule_HTTPS              TailscaleServeRule_Mode = 2
	TailscaleServeRule_TCP                TailscaleServeRule_Mode = 3
	TailscaleServeRule_TLS_TERMINATED_TCP TailscaleServeRule_Mode = 4
)

// Enum value maps for TailscaleServeRule_Mode.
var (
	TailscaleServeRule_Mode_name = map[int32]string{
		0: "UNSPECIFIED",
		1: "HTTP",
		2: "HTTPS",
		3: "TCP",
		4: "TLS_TERMINATED_TCP",
	}
	TailscaleServeRule_Mode_value = map[string]int32{
		"UNSPECIFIED":        0,
		"HTTP":               1,
		"HTTPS":              2,
		"TCP":                3,
		"TLS_TERMINATED_TCP": 4,
	}
)

func (x TailscaleServeRule_Mode) Enum() *TailscaleServeRule_Mode {
	p := new(TailscaleServeRule_Mode)
	*p = x
	return p
}

func (x TailscaleServeRule_Mode) String() string {
	return protoimpl.X.EnumStringOf(x.Descriptor(), protoreflect.EnumNumber(x))
}

func (TailscaleServeRule_Mode) Descriptor() protoreflect.EnumDescriptor {
	return file_daemon_tailscale_serve_proto_enumTypes[0].Descriptor()
}

func (TailscaleServeRule_Mode) Type() protoreflect.EnumType {
	return &file_daemon_tailscale_serve_proto_enumTypes[0]
}

func (x TailscaleServeRule_Mode) Number() protoreflect.EnumNumber {
	return protoreflect.EnumNumber(x)
}

// Deprecated: Use TailscaleServeRule_Mode.Descriptor instead.
func (TailscaleServeRule_Mode) EnumDescriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{0, 0}
}

type TailscaleServeRule struct {
	state         protoimpl.MessageState  `protogen:"open.v1"`
	Mode          TailscaleServeRule_Mode `protobuf:"varint,1,opt,name=mode,proto3,enum=daemon.tailscale_serve.TailscaleServeRule_Mode" json:"mode,omitempty"`
	Port          uint32                  `protobuf:"varint,2,opt,name=port,proto3" json:"port,omitempty"`
	Path          string                  `protobuf:"bytes,3,opt,name=path,proto3" json:"path,omitempty"`
	Target        string                  `protobuf:"bytes,4,opt,name=target,proto3" json:"target,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *TailscaleServeRule) Reset() {
	*x = TailscaleServeRule{}
	mi := &file_daemon_tailscale_serve_proto_msgTypes[0]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *TailscaleServeRule) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*TailscaleServeRule) ProtoMessage() {}

func (x *TailscaleServeRule) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_tailscale_serve_proto_msgTypes[0]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use TailscaleServeRule.ProtoReflect.Descriptor instead.
func (*TailscaleServeRule) Descriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{0}
}

func (x *TailscaleServeRule) GetMode() TailscaleServeRule_Mode {
	if x != nil {
		return x.Mode
	}
	return TailscaleServeRule_UNSPECIFIED
}

func (x *TailscaleServeRule) GetPort() uint32 {
	if x != nil {
		return x.Port
	}
	return 0
}

func (x *TailscaleServeRule) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

func (x *TailscaleServeRule) GetTarget() string {
	if x != nil {
		return x.Target
	}
	return ""
}

type ListTailscaleServeRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListTailscaleServeRequest) Reset() {
	*x = ListTailscaleServeRequest{}
	mi := &file_daemon_tailscale_serve_proto_msgTypes[1]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListTailscaleServeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListTailscaleServeRequest) ProtoMessage() {}

func (x *ListTailscaleServeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_tailscale_serve_proto_msgTypes[1]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListTailscaleServeRequest.ProtoReflect.Descriptor instead.
func (*ListTailscaleServeRequest) Descriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{1}
}

func (x *ListTailscaleServeRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

type ListTailscaleServeResponse struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	Rules         []*TailscaleServeRule  `protobuf:"bytes,1,rep,name=rules,proto3" json:"rules,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *ListTailscaleServeResponse) Reset() {
	*x = ListTailscaleServeResponse{}
	mi := &file_daemon_tailscale_serve_proto_msgTypes[2]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *ListTailscaleServeResponse) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*ListTailscaleServeResponse) ProtoMessage() {}

func (x *ListTailscaleServeResponse) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_tailscale_serve_proto_msgTypes[2]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use ListTailscaleServeResponse.ProtoReflect.Descriptor instead.
func (*ListTailscaleServeResponse) Descriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{2}
}

func (x *ListTailscaleServeResponse) GetRules() []*TailscaleServeRule {
	if x != nil {
		return x.Rules
	}
	return nil
}

type SetTailscaleServeRequest struct {
	state         protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag   string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Rule          *TailscaleServeRule    `protobuf:"bytes,2,opt,name=rule,proto3" json:"rule,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *SetTailscaleServeRequest) Reset() {
	*x = SetTailscaleServeRequest{}
	mi := &file_daemon_tailscale_serve_proto_msgTypes[3]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *SetTailscaleServeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*SetTailscaleServeRequest) ProtoMessage() {}

func (x *SetTailscaleServeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_tailscale_serve_proto_msgTypes[3]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use SetTailscaleServeRequest.ProtoReflect.Descriptor instead.
func (*SetTailscaleServeRequest) Descriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{3}
}

func (x *SetTailscaleServeRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *SetTailscaleServeRequest) GetRule() *TailscaleServeRule {
	if x != nil {
		return x.Rule
	}
	return nil
}

type RemoveTailscaleServeRequest struct {
	state       protoimpl.MessageState `protogen:"open.v1"`
	EndpointTag string                 `protobuf:"bytes,1,opt,name=endpointTag,proto3" json:"endpointTag,omitempty"`
	Port        uint32                 `protobuf:"varint,2,opt,name=port,proto3" json:"port,omitempty"`
	// An empty path removes the whole listener.
	Path          string `protobuf:"bytes,3,opt,name=path,proto3" json:"path,omitempty"`
	unknownFields protoimpl.UnknownFields
	sizeCache     protoimpl.SizeCache
}

func (x *RemoveTailscaleServeRequest) Reset() {
	*x = RemoveTailscaleServeRequest{}
	mi := &file_daemon_tailscale_serve_proto_msgTypes[4]
	ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
	ms.StoreMessageInfo(mi)
}

func (x *RemoveTailscaleServeRequest) String() string {
	return protoimpl.X.MessageStringOf(x)
}

func (*RemoveTailscaleServeRequest) ProtoMessage() {}

func (x *RemoveTailscaleServeRequest) ProtoReflect() protoreflect.Message {
	mi := &file_daemon_tailscale_serve_proto_msgTypes[4]
	if x != nil {
		ms := protoimpl.X.MessageStateOf(protoimpl.Pointer(x))
		if ms.LoadMessageInfo() == nil {
			ms.StoreMessageInfo(mi)
		}
		return ms
	}
	return mi.MessageOf(x)
}

// Deprecated: Use RemoveTailscaleServeRequest.ProtoReflect.Descriptor instead.
func (*RemoveTailscaleServeRequest) Descriptor() ([]byte, []int) {
	return file_daemon_tailscale_serve_proto_rawDescGZIP(), []int{4}
}

func (x *RemoveTailscaleServeRequest) GetEndpointTag() string {
	if x != nil {
		return x.EndpointTag
	}
	return ""
}

func (x *RemoveTailscaleServeRequest) GetPort() uint32 {
	if x != nil {
		return x.Port
	}
	return 0
}

func (x *RemoveTailscaleServeRequest) GetPath() string {
	if x != nil {
		return x.Path
	}
	return ""
}

var File_daemon_tailscale_serve_proto protoreflect.FileDescriptor

const file_daemon_tailscale_serve_proto_rawDesc = "" +
	"\n" +
	"\x1cdaemon/tailscale_serve.proto\x12\x16daemon.tailscale_serve\x1a\x1bgoogle/protobuf/empty.proto\"\xe8\x01\n" +
	"\x12TailscaleServeRule\x12C\n" +
	"\x04mode\x18\x01 \x01(\x0e2/.daemon.tailscale_serve.TailscaleServeRule.ModeR\x04mode\x12\x12\n" +
	"\x04port\x18\x02 \x01(\rR\x04port\x12\x12\n" +
	"\x04path\x18\x03 \x01(\tR\x04path\x12\x16\n" +
	"\x06target\x18\x04 \x01(\tR\x06target\"M\n" +
	"\x04Mode\x12\x0f\n" +
	"\vUNSPECIFIED\x10\x00\x12\b\n" +
	"\x04HTTP\x10\x01\x12\t\n" +
	"\x05HTTPS\x10\x02\x12\a\n" +
	"\x03TCP\x10\x03\x12\x16\n" +
	"\x12TLS_TERMINATED_TCP\x10\x04\"=\n" +
	"\x19ListTailscaleServeRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\"^\n" +
	"\x1aListTailscaleServeResponse\x12@\n" +
	"\x05rules\x18\x01 \x03(\v2*.daemon.tailscale_serve.TailscaleServeRuleR\x05rules\"|\n" +
	"\x18SetTailscaleServeRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12>\n" +
	"\x04rule\x18\x02 \x01(\v2*.daemon.tailscale_serve.TailscaleServeRuleR\x04rule\"g\n" +
	"\x1bRemoveTailscaleServeRequest\x12 \n" +
	"\vendpointTag\x18\x01 \x01(\tR\vendpointTag\x12\x12\n" +
	"\x04port\x18\x02 \x01(\rR\x04port\x12\x12\n" +
	"\x04path\x18\x03 \x01(\tR\x04path2\xde\x02\n" +
	"\x15TailscaleServeService\x12}\n" +
	"\x12ListTailscaleServe\x121.daemon.tailscale_serve.ListTailscaleServeRequest\x1a2.daemon.tailscale_serve.ListTailscaleServeResponse\"\x00\x12_\n" +
	"\x11SetTailscaleServe\x120.daemon.tailscale_serve.SetTailscaleServeRequest\x1a\x16.google.protobuf.Empty\"\x00\x12e\n" +
	"\x14RemoveTailscaleServe\x123.daemon.tailscale_serve.RemoveTailscaleServeRequest\x1a\x16.google.protobuf.Empty\"\x00B%Z#github.com/sagernet/sing-box/daemonb\x06proto3"

var (
	file_daemon_tailscale_serve_proto_rawDescOnce sync.Once
	file_daemon_tailscale_serve_proto_rawDescData []byte
)

func file_daemon_tailscale_serve_proto_rawDescGZIP() []byte {
	file_daemon_tailscale_serve_proto_rawDescOnce.Do(func() {
		file_daemon_tailscale_serve_proto_rawDescData = protoimpl.X.CompressGZIP(unsafe.Slice(unsafe.StringData(file_daemon_tailscale_serve_proto_rawDesc), len(file_daemon_tailscale_serve_proto_rawDesc)))
	})
	return file_daemon_tailscale_serve_proto_rawDescData
}

var (
	file_daemon_tailscale_serve_proto_enumTypes = make([]protoimpl.EnumInfo, 1)
	file_daemon_tailscale_serve_proto_msgTypes  = make([]protoimpl.MessageInfo, 5)
	file_daemon_tailscale_serve_proto_goTypes   = []any{
		TailscaleServeRule_Mode(0),          // 0: daemon.tailscale_serve.TailscaleServeRule.Mode
		(*TailscaleServeRule)(nil),          // 1: daemon.tailscale_serve.TailscaleServeRule
		(*ListTailscaleServeRequest)(nil),   // 2: daemon.tailscale_serve.ListTailscaleServeRequest
		(*ListTailscaleServeResponse)(nil),  // 3: daemon.tailscale_serve.ListTailscaleServeResponse
		(*SetTailscaleServeRequest)(nil),    // 4: daemon.tailscale_serve.SetTailscaleServeRequest
		(*RemoveTailscaleServeRequest)(nil), // 5: daemon.tailscale_serve.RemoveTailscaleServeRequest
		(*emptypb.Empty)(nil),               // 6: google.protobuf.Empty
	}
)

var file_daemon_tailscale_serve_proto_depIdxs = []int32{
	0, // 0: daemon.tailscale_serve.TailscaleServeRule.mode:type_name -> daemon.tailscale_serve.TailscaleServeRule.Mode
	1, // 1: daemon.tailscale_serve.ListTailscaleServeResponse.rules:type_name -> daemon.tailscale_serve.TailscaleServeRule
	1, // 2: daemon.tailscale_serve.SetTailscaleServeRequest.rule:type_name -> daemon.tailscale_serve.TailscaleServeRule
	2, // 3: daemon.tailscale_serve.TailscaleServeService.ListTailscaleServe:input_type -> daemon.tailscale_serve.ListTailscaleServeRequest
	4, // 4: daemon.tailscale_serve.TailscaleServeService.SetTailscaleServe:input_type -> daemon.tailscale_serve.SetTailscaleServeRequest
	5, // 5: daemon.tailscale_serve.TailscaleServeService.RemoveTailscaleServe:input_type -> daemon.tailscale_serve.RemoveTailscaleServeRequest
	3, // 6: daemon.tailscale_serve.TailscaleServeService.ListTailscaleServe:output_type -> daemon.tailscale_serve.ListTailscaleServeResponse
	6, // 7: daemon.tailscale_serve.TailscaleServeService.SetTailscaleServe:output_type -> google.protobuf.Empty
	6, // 8: daemon.tailscale_serve.TailscaleServeService.RemoveTailscaleServe:output_type -> google.protobuf.Empty
	6, // [6:9] is the sub-list for method output_type
	3, // [3:6] is the sub-list for method input_type
	3, // [3:3] is the sub-list for extension type_name
	3, // [3:3] is the sub-list for extension extendee
	0, // [0:3] is the sub-list for field type_name
}

func init() { file_daemon_tailscale_serve_proto_init() }
func file_daemon_tailscale_serve_proto_init() {
	if File_daemon_tailscale_serve_proto != nil {
		return
	}
	type x struct{}
	out := protoimpl.TypeBuilder{
		File: protoimpl.DescBuilder{
			GoPackagePath: reflect.TypeOf(x{}).PkgPath(),
			RawDescriptor: unsafe.Slice(unsafe.StringData(file_daemon_tailscale_serve_proto_rawDesc), len(file_daemon_tailscale_serve_proto_rawDesc)),
			NumEnums:      1,
			NumMessages:   5,
			NumExtensions: 0,
			NumServices:   1,
		},
		GoTypes:           file_daemon_tailscale_serve_proto_goTypes,
		DependencyIndexes: file_daemon_tailscale_serve_proto_depIdxs,
		EnumInfos:         file_daemon_tailscale_serve_proto_enumTypes,
		MessageInfos:      file_daemon_tailscale_serve_proto_msgTypes,
	}.Build()
	File_daemon_tailscale_serve_proto = out.File
	file_daemon_tailscale_serve_proto_goTypes = nil
	file_daemon_tailscale_serve_proto_depIdxs = nil
}
