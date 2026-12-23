package client

import (
	"context"
	"errors"
	"fmt"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/GeneStevens/seq/agentkit"
	pb "github.com/GeneStevens/seq/protocol/seqv1"
)

// The whole dale (SEQ-522): the server sends the region map only when asked,
// and the agent toolkit has no call that asks for it. So it is asked for on a
// short connection of its own: hello with the session's credential, no
// character chosen (any signed-in session may ask), the one question, and the
// connection closed. The play connection is not touched. When the toolkit
// gains the call, this goes.

// regionReadLimit is the most one message of the side connection may be: the
// region map is about 75 KB for five zones.
const regionReadLimit = 8 << 20

// RegionMap asks the server for the whole dale and folds the answer into the
// model, as if it had come on the play connection. The answer's refusal
// ("unavailable") is in the model's Region; an error is a question that was
// not answered.
func (s *Session) RegionMap(ctx context.Context) error {
	conn, err := dialSide(ctx, s.cfg.URL, s.cfg.TLS)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(websocket.StatusNormalClosure, "") }()
	conn.SetReadLimit(regionReadLimit)
	write := func(m *pb.ClientMessage) error {
		b, err := proto.Marshal(m)
		if err != nil {
			return err
		}
		return conn.Write(ctx, websocket.MessageBinary, b)
	}
	hello := &pb.Hello{ProtocolVersion: agentkit.ProtocolVersion, Credential: s.cfg.Credential, Client: ClientLabel, Features: []string{}}
	if err := write(&pb.ClientMessage{Body: &pb.ClientMessage_Hello{Hello: hello}}); err != nil {
		return err
	}
	const id = "dale"
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return err
		}
		var m pb.ServerMessage
		if err := proto.Unmarshal(b, &m); err != nil {
			return errors.New("the server sent something that is not a protocol message")
		}
		switch body := m.GetBody().(type) {
		case *pb.ServerMessage_Welcome:
			if err := write(&pb.ClientMessage{Body: &pb.ClientMessage_RegionMap{RegionMap: &pb.RegionMapRequest{RequestId: id}}}); err != nil {
				return err
			}
		case *pb.ServerMessage_Error:
			return fmt.Errorf("refused: %s", body.Error.GetMessage())
		case *pb.ServerMessage_RegionMap:
			if body.RegionMap.GetRequestId() == id {
				s.onMessage(nil, &m)
				return nil
			}
		}
	}
}
