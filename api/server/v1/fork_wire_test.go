package serverv1

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func TestForkVersionWireCompatibility(t *testing.T) {
	wire := protowire.AppendString(protowire.AppendTag(nil, 5, protowire.BytesType), "v1.3.0")
	wire = protowire.AppendString(protowire.AppendTag(wire, 6, protowire.BytesType), "v1.3.1")
	var status PushServerStatusRequest
	if err := proto.Unmarshal(wire, &status); err != nil {
		t.Fatal(err)
	}
	if status.Version != "v1.3.0" || status.LatestVersion != "v1.3.1" {
		t.Fatalf("legacy status lost: %v", &status)
	}
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"version": 5, "latest_version": 6, "listener_revision": 1001, "listener_certificates": 1002} {
		field := status.ProtoReflect().Descriptor().Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("status field %s must retain wire number %d", name, number)
		}
	}
	var config QueryServerProtocolConfigData
	for name, number := range map[protoreflect.Name]protoreflect.FieldNumber{"target_version": 10, "listener_revision": 1001} {
		field := config.ProtoReflect().Descriptor().Fields().ByName(name)
		if field == nil || field.Number() != number {
			t.Fatalf("config field %s must retain wire number %d", name, number)
		}
	}
}
