/*
Copyright 2026 The thopus Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package ports

import (
	"context"
	"errors"
	"time"
)

// ChatConfig is how to reach one chat host as the factory's bot. It is
// comparable: thopus-chat keys the hosts it built by it.
type ChatConfig struct {
	// Address is the host's address, http(s)://host[:port] with an optional
	// path.
	Address string
	// Token is the bot's token, from the Chat's Secret.
	Token string
	// AppToken is a second token, from the same Secret, for a host whose bot
	// opens its own connection to read the rooms; "" for a host that needs
	// none, and for the operator, which reads no rooms.
	AppToken string
}

// ChatRoomSpec is a room EnsureRoom finds or makes. A host without Spaces
// (model.ChatSystem) is never asked for a Space nor given a Parent.
type ChatRoomSpec struct {
	// ID is the room's ID as last recorded, "" for none: the room is kept
	// while the bot is in it.
	ID string
	// Alias is the localpart of the room's alias: the room is found by it
	// when ID finds none, and made with it.
	Alias string
	// Name and Topic are the room's when it is made; an existing room's name
	// follows Name.
	Name  string
	Topic string
	// Space makes the room a Space.
	Space bool
	// Parent is the room ID of the Space the room belongs to, "" for none:
	// the Space lists it as a child and the room names the Space its parent.
	Parent string
}

// ChatRoom is a room EnsureRoom found or made.
type ChatRoom struct {
	// ID is the room's ID; Alias its full alias, as the host spells it.
	ID    string
	Alias string
	// Created says EnsureRoom made it, or finished making one a call before
	// left half made: nobody was invited to it yet, so the caller invites
	// its people to it. A room found any other way is not Created, even
	// when people left it: the caller never invites them back (#159).
	Created bool
}

// ChatMessage is a message in plain text and in the markup the host reads
// (model.ChatSystem).
type ChatMessage struct {
	Text string
	// Formatted is the message in the host's markup; "" sends Text alone.
	Formatted string
}

// ChatEvent is a message a person posted in a room the bot is in.
type ChatEvent struct {
	// Room and ID say where and which event.
	Room string
	ID   string
	// Sender is the poster's user ID.
	Sender string
	// Text is the message's plain text.
	Text string
	// ThreadRoot is the event the message answers in a thread, "" outside one.
	ThreadRoot string
	// Replaces is the event an edit replaces, "" for a new message: an edit
	// runs no command again.
	Replaces string
	// Time is when the host received it, never the zero time.
	Time time.Time
}

// ChatSync is what happened since a sync's token.
type ChatSync struct {
	// Next is the token the next sync starts from, never "", and not the
	// token this sync started from when Events holds a message.
	Next string
	// Events are the new messages, a room's oldest first; the messages of
	// two rooms come in no promised order.
	Events []ChatEvent
}

// ChatHost is the chat port (docs/plans/done/requests-and-chat.md): the operator
// makes a Chat's rooms with it, and its Space on a host that has Spaces, and
// thopus-chat posts, threads, edits, reacts and reads the rooms. One value
// speaks as one bot on one host. What the two rely on of every adapter is
// the suite contract.ChatHost (internal/ports/contract/chathost.go), which
// each adapter's tests run.
type ChatHost interface {
	// WhoAmI is the bot's user ID; ErrChatCredentialRefused when the host
	// doesn't know the token.
	WhoAmI(ctx context.Context) (string, error)
	// EnsureRoom finds the room spec describes, by its ID and then its alias,
	// among the rooms the bot is in, or makes it: private, invite only and
	// unencrypted. It makes an existing room's name and Space link match the
	// spec. An alias held by a room the bot is not in is ErrChatAliasTaken.
	// A token the host doesn't know is ErrChatCredentialRefused, as
	// WhoAmI's.
	EnsureRoom(ctx context.Context, spec ChatRoomSpec) (ChatRoom, error)
	// Invite invites user to room; a user already invited or in the room is
	// no error. A person the host answers it will not invite, one it has no
	// account for or whose account it closed, is a ChatInviteRefusedError
	// naming them and the host's error code: theirs alone, so the caller
	// goes on with the others (#251). Any other error, a host it could not
	// reach, a rate limit or a refused token, is not one.
	Invite(ctx context.Context, room, user string) error
	// Send posts msg in room and returns its event ID.
	Send(ctx context.Context, room string, msg ChatMessage) (string, error)
	// Reply posts msg in the thread whose root is threadRoot.
	Reply(ctx context.Context, room, threadRoot string, msg ChatMessage) (string, error)
	// Edit replaces the text of the bot's event with msg.
	Edit(ctx context.Context, room, event string, msg ChatMessage) (string, error)
	// React puts the reaction key, such as ✅, on event.
	React(ctx context.Context, room, event, key string) (string, error)
	// Sync returns the messages people posted in the bot's rooms since the
	// token since ("" for the first sync), each once and none of the bot's
	// own, waiting up to wait for one: with a wait of 0 it returns at once,
	// with or without messages.
	Sync(ctx context.Context, since string, wait time.Duration) (ChatSync, error)
	// Close lets go of what the value holds open, such as a connection Sync
	// opened that the host sends each event to one of; it takes no call
	// after. Whoever built the value closes it when done with it, as
	// thopus-chat does with one a new token replaces. A second Close does
	// nothing.
	Close()
}

// ChatHosts builds the ChatHost of one host and bot. cmd/main.go and
// cmd/thopus-chat give one per chat host, by the name of its model.ChatSystem.
type ChatHosts func(cfg ChatConfig) (ChatHost, error)

// ErrChatCredentialRefused is a token the host doesn't take.
var ErrChatCredentialRefused = errors.New("the chat host refused the bot's token")

// ErrChatScopeMissing is a token the host takes but that lacks a permission
// (a scope) the call needs. A Chat's Ready condition names it ScopeMissing
// (docs/plans/done/requests-and-chat.md, decision 9).
var ErrChatScopeMissing = errors.New("the bot's token lacks a scope the call needs")

// ChatScopeMissingError is ErrChatScopeMissing naming the scope.
type ChatScopeMissingError struct {
	// Scope is the scope the host says the call needs, as the host spells
	// it; "" when the host named none.
	Scope string
}

func (e *ChatScopeMissingError) Error() string {
	if e.Scope == "" {
		return ErrChatScopeMissing.Error()
	}
	return ErrChatScopeMissing.Error() + ": " + e.Scope
}

// Is makes the error ErrChatScopeMissing.
func (e *ChatScopeMissingError) Is(target error) bool { return target == ErrChatScopeMissing }

// ErrChatInviteRefused is a person the chat host answers it will not
// invite: it has no account for them, or closed theirs (#251). The host was
// reached, and the refusal is that person's alone.
var ErrChatInviteRefused = errors.New("the chat host refused to invite the person")

// ChatInviteRefusedError is ErrChatInviteRefused naming the person and the
// host's error code.
type ChatInviteRefusedError struct {
	// User is the person's user ID, as Invite was given it.
	User string
	// Code is the host's error code, as the host spells it, such as
	// M_NOT_FOUND or user_not_found.
	Code string
}

func (e *ChatInviteRefusedError) Error() string {
	return "the chat host refused to invite " + e.User + ": " + e.Code
}

// Is makes the error ErrChatInviteRefused.
func (e *ChatInviteRefusedError) Is(target error) bool { return target == ErrChatInviteRefused }

// ErrChatAliasTaken is an alias held by a room the bot is not in.
var ErrChatAliasTaken = errors.New("the alias belongs to a room the bot is not in")

// ChatAliasTakenError is ErrChatAliasTaken naming the alias.
type ChatAliasTakenError struct {
	// Alias is the full alias, as the host spells it.
	Alias string
}

func (e *ChatAliasTakenError) Error() string { return ErrChatAliasTaken.Error() + ": " + e.Alias }

// Is makes the error ErrChatAliasTaken.
func (e *ChatAliasTakenError) Is(target error) bool { return target == ErrChatAliasTaken }
