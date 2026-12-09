package types

import (
	"testing"

	"github.com/mtgo-labs/mtgo/tg"
)

func TestChatForumSidebarFlag(t *testing.T) {
	chat := ParseChatFromChat(&tg.Channel{ID: 100, AccessHash: 5, Title: "forum", Forum: true, ForumTabs: true, ForumSidebar: true})
	if chat == nil || !chat.HasForumTabs || !chat.HasForumSidebar {
		t.Errorf("chat forum flags = tabs %v sidebar %v, want both set", chat.HasForumTabs, chat.HasForumSidebar)
	}

	chat = ParseChatFromChat(&tg.Channel{ID: 101, AccessHash: 5, Title: "plain", Forum: true})
	if chat == nil || chat.HasForumSidebar {
		t.Errorf("chat has sidebar = %v, want false without the flag", chat.HasForumSidebar)
	}
}

func TestChatWelcomeMessagesFlag(t *testing.T) {
	full := &tg.ChannelFull{HasWelcomeMessages: true}
	chat := &Chat{}
	EnrichChatFull(chat, full)
	if !chat.HasWelcomeMessages {
		t.Error("channel full: HasWelcomeMessages = false, want true")
	}

	EnrichChatFull(chat, &tg.ChannelFull{})
	if chat.HasWelcomeMessages {
		t.Error("channel full without the flag: HasWelcomeMessages = true, want false")
	}

	chat = &Chat{}
	EnrichChatFull(chat, &tg.ChatFull{HasWelcomeMessages: true})
	if !chat.HasWelcomeMessages {
		t.Error("basic chat full: HasWelcomeMessages = false, want true")
	}
}

func TestParseMessageEntityTonAddress(t *testing.T) {
	entity := ParseMessageEntity(&tg.MessageEntityTonAddress{Offset: 4, Length: 48})
	if entity == nil || entity.Type != MessageEntityTypeTonAddress || entity.Offset != 4 || entity.Length != 48 {
		t.Errorf("entity = %#v, want a ton_address entity over the address", entity)
	}
	entities := ParseMessageEntities([]tg.MessageEntityClass{&tg.MessageEntityTonAddress{Offset: 0, Length: 10}})
	if len(entities) != 1 || entities[0].Type != MessageEntityTypeTonAddress {
		t.Errorf("entities = %#v, want one ton_address entity", entities)
	}
}
