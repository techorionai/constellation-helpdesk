package commands

import "context"

// ChannelMCP is the channel value of a change that a tool call of the MCP
// server makes. A change of the REST API has no channel value.
const ChannelMCP = "mcp"

type channelKey struct{}

// WithChannel returns a context that tells the commands which channel made the
// call. The commands put the value in the details of each audit entry.
func WithChannel(ctx context.Context, channel string) context.Context {
	return context.WithValue(ctx, channelKey{}, channel)
}

// ChannelOf returns the channel of the context, or an empty text.
func ChannelOf(ctx context.Context) string {
	c, _ := ctx.Value(channelKey{}).(string)
	return c
}

// withChannel adds the channel of the context to the details of an audit entry.
// It does not change the given map. It returns the given details if the context
// has no channel.
func withChannel(ctx context.Context, details map[string]any) map[string]any {
	c := ChannelOf(ctx)
	if c == "" {
		return details
	}
	out := make(map[string]any, len(details)+1)
	for k, v := range details {
		out[k] = v
	}
	out["channel"] = c
	return out
}
