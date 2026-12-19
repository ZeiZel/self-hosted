package telegram

import (
	"fmt"
	"strconv"
	"strings"
)

func parseCommand(text string) (string, []string) {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return "", nil
	}
	cmd := strings.TrimPrefix(fields[0], "/")
	if i := strings.Index(cmd, "@"); i >= 0 { // strip @botname
		cmd = cmd[:i]
	}
	return cmd, fields[1:]
}

// DiscoverChatID polls once for updates and returns the first chat id seen
// (used by `bot init` chat-id auto-discovery).
func (c *Client) DiscoverChatID() (string, error) {
	updates, err := c.GetUpdates(0, 0)
	if err != nil {
		return "", err
	}
	for _, u := range updates {
		if u.Message != nil {
			return strconv.FormatInt(u.Message.Chat.ID, 10), nil
		}
	}
	return "", fmt.Errorf("no messages found — send a message to the bot first")
}
