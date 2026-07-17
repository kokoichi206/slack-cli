package slack

import (
	"context"
	"net/url"
	"strconv"
	"strings"
)

// AuthTest は auth.test を呼び、トークンの有効性とワークスペース情報を返す。
func (c *Client) AuthTest(ctx context.Context) (*AuthTest, error) {
	var res AuthTest
	if err := c.do(ctx, "auth.test", nil, &res); err != nil {
		return nil, err
	}
	return &res, nil
}

// ConversationsParams は ConversationsList の絞り込み条件。
type ConversationsParams struct {
	Types           []string // public_channel, private_channel, mpim, im
	ExcludeArchived bool
	Limit           int    // 1 ページあたり(API 上限 1000)
	Cursor          string // 空なら先頭ページ
}

// ConversationsList は 1 ページ分のチャンネルと次カーソルを返す。
// カーソルが尽きると nextCursor は空文字。
func (c *Client) ConversationsList(ctx context.Context, p ConversationsParams) (channels []Channel, nextCursor string, err error) {
	form := url.Values{}
	if len(p.Types) > 0 {
		form.Set("types", strings.Join(p.Types, ","))
	}
	if p.ExcludeArchived {
		form.Set("exclude_archived", "true")
	}
	if p.Limit > 0 {
		form.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.Cursor != "" {
		form.Set("cursor", p.Cursor)
	}
	var res struct {
		apiCursor
		Channels []Channel `json:"channels"`
	}
	if err := c.do(ctx, "conversations.list", form, &res); err != nil {
		return nil, "", err
	}
	return nonNilChannels(res.Channels), res.ResponseMetadata.NextCursor, nil
}

func (c *Client) ConversationsInfo(ctx context.Context, channel string) (*Channel, error) {
	form := url.Values{"channel": {channel}}
	var res struct {
		Channel Channel `json:"channel"`
	}
	if err := c.do(ctx, "conversations.info", form, &res); err != nil {
		return nil, err
	}
	return &res.Channel, nil
}

// HistoryParams は ConversationsHistory の絞り込み条件。
type HistoryParams struct {
	Channel string
	Limit   int
	Oldest  string // ts(含む/含まないは Slack 既定に従う)
	Latest  string
	Cursor  string
}

// ConversationsHistory は 1 ページ分のメッセージ(新しい順)と次カーソルを返す。
func (c *Client) ConversationsHistory(ctx context.Context, p HistoryParams) (messages []Message, nextCursor string, err error) {
	form := url.Values{"channel": {p.Channel}}
	if p.Limit > 0 {
		form.Set("limit", strconv.Itoa(p.Limit))
	}
	if p.Oldest != "" {
		form.Set("oldest", p.Oldest)
	}
	if p.Latest != "" {
		form.Set("latest", p.Latest)
	}
	if p.Cursor != "" {
		form.Set("cursor", p.Cursor)
	}
	var res struct {
		apiCursor
		Messages []Message `json:"messages"`
	}
	if err := c.do(ctx, "conversations.history", form, &res); err != nil {
		return nil, "", err
	}
	return nonNilMessages(res.Messages), res.ResponseMetadata.NextCursor, nil
}

// ConversationsReplies はスレッド(親 ts)の返信を時系列順(親メッセージが先頭、以降古い順→新しい順)で返す。
func (c *Client) ConversationsReplies(ctx context.Context, channel, threadTS string, limit int, cursor string) (messages []Message, nextCursor string, err error) {
	form := url.Values{"channel": {channel}, "ts": {threadTS}}
	if limit > 0 {
		form.Set("limit", strconv.Itoa(limit))
	}
	if cursor != "" {
		form.Set("cursor", cursor)
	}
	var res struct {
		apiCursor
		Messages []Message `json:"messages"`
	}
	if err := c.do(ctx, "conversations.replies", form, &res); err != nil {
		return nil, "", err
	}
	return nonNilMessages(res.Messages), res.ResponseMetadata.NextCursor, nil
}

// ConversationsOpen はユーザー ID 群との DM/グループ DM を開き、そのチャンネル ID を返す。
func (c *Client) ConversationsOpen(ctx context.Context, users []string) (string, error) {
	form := url.Values{"users": {strings.Join(users, ",")}}
	var res struct {
		Channel struct {
			ID string `json:"id"`
		} `json:"channel"`
	}
	if err := c.do(ctx, "conversations.open", form, &res); err != nil {
		return "", err
	}
	return res.Channel.ID, nil
}

// PostMessage は chat.postMessage でメッセージを送る。threadTS が空でなければスレッド返信になる。
func (c *Client) PostMessage(ctx context.Context, channel, text, threadTS string) (channelID, ts string, err error) {
	form := url.Values{"channel": {channel}, "text": {text}}
	if threadTS != "" {
		form.Set("thread_ts", threadTS)
	}
	var res struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err := c.do(ctx, "chat.postMessage", form, &res); err != nil {
		return "", "", err
	}
	return res.Channel, res.TS, nil
}

// UpdateMessage は chat.update で自分のメッセージ本文を書き換える。
func (c *Client) UpdateMessage(ctx context.Context, channel, ts, text string) (channelID, updatedTS string, err error) {
	form := url.Values{"channel": {channel}, "ts": {ts}, "text": {text}}
	var res struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err := c.do(ctx, "chat.update", form, &res); err != nil {
		return "", "", err
	}
	return res.Channel, res.TS, nil
}

// DeleteMessage は chat.delete で自分のメッセージを削除する。
func (c *Client) DeleteMessage(ctx context.Context, channel, ts string) (channelID, deletedTS string, err error) {
	form := url.Values{"channel": {channel}, "ts": {ts}}
	var res struct {
		Channel string `json:"channel"`
		TS      string `json:"ts"`
	}
	if err := c.do(ctx, "chat.delete", form, &res); err != nil {
		return "", "", err
	}
	return res.Channel, res.TS, nil
}

// AddReaction は reactions.add で ts のメッセージに emoji(コロンなしの名前)を付ける。
func (c *Client) AddReaction(ctx context.Context, channel, ts, emoji string) error {
	return c.do(ctx, "reactions.add", reactionForm(channel, ts, emoji), nil)
}

// RemoveReaction は reactions.remove で ts のメッセージから emoji を外す。
func (c *Client) RemoveReaction(ctx context.Context, channel, ts, emoji string) error {
	return c.do(ctx, "reactions.remove", reactionForm(channel, ts, emoji), nil)
}

func reactionForm(channel, ts, emoji string) url.Values {
	return url.Values{
		"channel":   {channel},
		"timestamp": {ts},
		"name":      {strings.Trim(emoji, ":")},
	}
}

// SearchMessages は search.messages で全文検索する。count は 1 ページ件数、page は 1 始まり。
func (c *Client) SearchMessages(ctx context.Context, query string, count, page int) (*SearchResult, error) {
	form := url.Values{"query": {query}}
	if count > 0 {
		form.Set("count", strconv.Itoa(count))
	}
	if page > 0 {
		form.Set("page", strconv.Itoa(page))
	}
	var res struct {
		Messages SearchResult `json:"messages"`
	}
	if err := c.do(ctx, "search.messages", form, &res); err != nil {
		return nil, err
	}
	if res.Messages.Matches == nil {
		res.Messages.Matches = []SearchMatch{}
	}
	return &res.Messages, nil
}

func (c *Client) UsersInfo(ctx context.Context, user string) (*User, error) {
	form := url.Values{"user": {user}}
	var res struct {
		User User `json:"user"`
	}
	if err := c.do(ctx, "users.info", form, &res); err != nil {
		return nil, err
	}
	return &res.User, nil
}

// apiCursor はカーソルページネーションの next_cursor を拾うための共通埋め込み。
type apiCursor struct {
	ResponseMetadata struct {
		NextCursor string `json:"next_cursor"`
	} `json:"response_metadata"`
}

// nonNilChannels / nonNilMessages は JSON 出力を null でなく [] にするための正規化。
func nonNilChannels(v []Channel) []Channel {
	if v == nil {
		return []Channel{}
	}
	return v
}

func nonNilMessages(v []Message) []Message {
	if v == nil {
		return []Message{}
	}
	return v
}
