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

package model

import (
	"fmt"
	"maps"
	"slices"
)

// ChatSystem is what a chat host means to a Chat: whether it has Spaces,
// which keys of the Chat's Secret hold the bot's tokens and which markup a
// post is written in. Each host is one row in chatSystems, as each CI
// system is one row in ciSystems (docs/plans/done/requests-and-chat.md,
// decision 5); the Chat controller and thopus-chat ask the row and assume
// nothing of the host.
type ChatSystem struct {
	// Name names the host, as cmd/main.go and cmd/thopus-chat key its adapter.
	Name string
	// Spaces says the host groups rooms in a Space: the controller makes the
	// Chat's Space first and each room in it. On a host without, the rooms
	// stand alone and status.space stays unset.
	Spaces bool
	// TokenKey is the key of the Chat's Secret that holds the bot's token,
	// which the operator and thopus-chat read.
	TokenKey string
	// AppTokenKey is the key of a second token, which thopus-chat alone reads
	// to open its own connection to the host; "" for a host that needs none.
	AppTokenKey string
	// Markup is what the host reads a formatted post in, such as
	// ChatMarkupHTML; "" for plain text alone.
	Markup string
	// People is the field of a Chat that lists who may speak to the factory
	// on the host, each by the ID a message's sender carries there.
	People string
	// AddressFlag is the operator's flag that gives the host's address to
	// a Chat that names none.
	AddressFlag string
}

// ChatMarkupHTML is a post as HTML (ChatPost.HTML).
const ChatMarkupHTML = "html"

// ChatMarkupMrkdwn is a post as Slack's mrkdwn (ChatPost.Mrkdwn).
const ChatMarkupMrkdwn = "mrkdwn"

// ChatMatrix names Matrix, the chat host of the chart's homeserver.
const ChatMatrix = "matrix"

// ChatSlack names Slack.
const ChatSlack = "slack"

// The keys of a Slack Chat's Secret (docs/plans/done/requests-and-chat.md,
// decision 9): the bot token, which the operator and thopus-chat read, and
// the app-level token, which thopus-chat alone reads, to open its socket.
const (
	ChatSlackBotTokenKey = "botToken" //nolint:gosec // a key name, not a credential
	ChatSlackAppTokenKey = "appToken" //nolint:gosec // a key name, not a credential
)

// ChatSystemDefault is the host of a Chat that names none in spec.host, as
// one written before the field: the CRD's default for it.
const ChatSystemDefault = ChatMatrix

// ChatHostName is the name of the host a Chat's spec.host names, the
// default when it names none.
func ChatHostName(host string) string {
	if host == "" {
		return ChatSystemDefault
	}
	return host
}

// chatSystems are the chat hosts the factory knows, by name.
var chatSystems = map[string]ChatSystem{
	// Matrix groups rooms in Spaces, takes one access token and reads the
	// HTML subset of a message's formatted_body.
	ChatMatrix: {Name: ChatMatrix, Spaces: true, TokenKey: ChatTokenKey, Markup: ChatMarkupHTML,
		People: "spec.people", AddressFlag: "--chat-homeserver"},
	// Slack has no Space: the workspace is one (decision 5). Its bot token
	// makes and posts in the channels, its app-level token opens the Socket
	// Mode connection thopus-chat reads them on, and a post is mrkdwn.
	ChatSlack: {Name: ChatSlack, TokenKey: ChatSlackBotTokenKey, AppTokenKey: ChatSlackAppTokenKey,
		Markup: ChatMarkupMrkdwn, People: "spec.slack.people", AddressFlag: "--chat-slack-api-url"},
}

// Keys are the keys of a Chat's Secret the host's bot takes, its token's
// first.
func (s ChatSystem) Keys() []string {
	if s.AppTokenKey == "" {
		return []string{s.TokenKey}
	}
	return []string{s.TokenKey, s.AppTokenKey}
}

// ChatSystemNames names the chat hosts the factory knows, sorted.
func ChatSystemNames() []string {
	return slices.Sorted(maps.Keys(chatSystems))
}

// ChatSystemByName returns the chat host name names.
func ChatSystemByName(name string) (ChatSystem, error) {
	s, ok := chatSystems[name]
	if !ok {
		return ChatSystem{}, fmt.Errorf("unknown chat host %q", name)
	}
	return s, nil
}

// Format is p in the host's markup, "" for a host that reads plain text
// alone.
func (s ChatSystem) Format(p ChatPost) string {
	switch s.Markup {
	case ChatMarkupHTML:
		return p.HTML()
	case ChatMarkupMrkdwn:
		return p.Mrkdwn()
	}
	return ""
}
