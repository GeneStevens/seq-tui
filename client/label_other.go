//go:build !js

package client

// ClientLabel is the label hello gives of this client, for the server's session
// log and its count of who plays how: the terminal program. Without it the
// toolkit says "agentkit", and the server takes a person's terminal for an
// agent client.
const ClientLabel = "seq-tui"
