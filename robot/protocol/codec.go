package protocol

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	robotv1 "github.com/klever-coex/clover2-cli/robot/protocol/gen/clover2/robot/v1"
)

const (
	Route            = "/api/v1/rpc"
	ContentTypeJSON  = "application/json"
	ContentTypeProto = "application/x-protobuf"

	MaxMessageBytes = 4 << 20
)

func Marshal(contentType string, msg proto.Message) ([]byte, error) {
	if contentType == ContentTypeProto {
		return proto.Marshal(msg)
	}

	return protojson.Marshal(msg)
}

func Unmarshal(contentType string, data []byte, msg proto.Message) error {
	if contentType == ContentTypeProto {
		return proto.Unmarshal(data, msg)
	}

	return protojson.Unmarshal(data, msg)
}

// Error is returned by every Caller; transport failures use ERROR_CODE_UNAVAILABLE.
type Error struct {
	Code    robotv1.ErrorCode
	Message string
	Err     error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return e.Message + ": " + e.Err.Error()
	}

	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Err
}

func NewError(code robotv1.ErrorCode, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}
