package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"testing"
	"time"

	protocolv1 "github.com/cnooljaw/gsr/protocol/gen/go/gsr/protocol/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

// 验证真实插件入口声明 proto3 optional 支持，且字段 presence 不改变消息目录内容。
func TestGeneratorProto3Optional(t *testing.T) {
	if os.Getenv("GSR_REGISTRY_PLUGIN_HELPER") == "1" {
		// protogen.Run 不接受命令行参数；子进程只通过 stdin/stdout 交换插件消息。
		os.Args = os.Args[:1]
		main()
		os.Exit(0)
	}
	var baseline *pluginpb.CodeGeneratorResponse_File
	for _, optional := range []bool{false, true} {
		request := optionalRegistryRequest(optional)
		input, err := proto.Marshal(request)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestGeneratorProto3Optional$")
		command.Env = append(os.Environ(), "GSR_REGISTRY_PLUGIN_HELPER=1")
		command.Stdin = bytes.NewReader(input)
		var stderr bytes.Buffer
		command.Stderr = &stderr
		output, err := command.Output()
		cancel()
		if err != nil {
			t.Fatalf("plugin optional=%t: %v; stderr=%s", optional, err, stderr.String())
		}
		var response pluginpb.CodeGeneratorResponse
		if err := proto.Unmarshal(output, &response); err != nil {
			t.Fatal(err)
		}
		if response.GetError() != "" || len(response.File) != 1 {
			t.Fatalf("plugin optional=%t: %v", optional, &response)
		}
		feature := uint64(pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL)
		if response.GetSupportedFeatures()&feature == 0 {
			t.Errorf("plugin optional=%t did not advertise proto3 optional support", optional)
		}
		if response.File[0].GetName() != "protocol/game_registry.pb.go" {
			t.Fatalf("unexpected catalog path: %q", response.File[0].GetName())
		}
		if baseline == nil {
			baseline = response.File[0]
		} else if !proto.Equal(baseline, response.File[0]) {
			t.Fatal("optional field changed the generated catalog")
		}
	}
}

func optionalRegistryRequest(optional bool) *pluginpb.CodeGeneratorRequest {
	route := &descriptorpb.EnumValueOptions{}
	proto.SetExtension(route, protocolv1.E_MessageRoute, &protocolv1.MessageRoute{
		PayloadType: "game.RoundEnded",
		Direction:   protocolv1.Direction_DIRECTION_SERVER_TO_CLIENT,
		Kind:        protocolv1.Kind_KIND_PUSH,
	})
	seat := &descriptorpb.FieldDescriptorProto{
		Name: proto.String("winner_seat"), Number: proto.Int32(1),
		Label: descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:  descriptorpb.FieldDescriptorProto_TYPE_INT32.Enum(),
	}
	message := &descriptorpb.DescriptorProto{Name: proto.String("RoundEnded"), Field: []*descriptorpb.FieldDescriptorProto{seat}}
	if optional {
		seat.Proto3Optional = proto.Bool(true)
		seat.OneofIndex = proto.Int32(0)
		message.OneofDecl = []*descriptorpb.OneofDescriptorProto{{Name: proto.String("_winner_seat")}}
	}
	file := &descriptorpb.FileDescriptorProto{
		Name: proto.String("game.proto"), Package: proto.String("game"), Syntax: proto.String("proto3"),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/game/protocol;gamepb")},
		Dependency:  []string{"gsr/protocol/v1/options.proto"},
		MessageType: []*descriptorpb.DescriptorProto{message},
		EnumType: []*descriptorpb.EnumDescriptorProto{{
			Name: proto.String("MsgId"),
			Value: []*descriptorpb.EnumValueDescriptorProto{
				{Name: proto.String("MSG_ID_UNSPECIFIED"), Number: proto.Int32(0)},
				{Name: proto.String("S2C_ROUND_ENDED"), Number: proto.Int32(1001), Options: route},
			},
		}},
	}
	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"game.proto"},
		Parameter:      proto.String("module_path=example.com/game"),
		ProtoFile: []*descriptorpb.FileDescriptorProto{
			protodesc.ToFileDescriptorProto(descriptorpb.File_google_protobuf_descriptor_proto),
			protodesc.ToFileDescriptorProto(protocolv1.File_gsr_protocol_v1_options_proto),
			file,
		},
	}
}
