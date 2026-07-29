package slack

import (
	"encoding/json"
	"strings"
)

// 型は Slack Web API のレスポンススキーマに厳密に一致させる(JSON 出力の安定性を優先)。
// 参照: https://api.slack.com/methods

type AuthTest struct {
	URL    string `json:"url"`
	Team   string `json:"team"`
	User   string `json:"user"`
	TeamID string `json:"team_id"`
	UserID string `json:"user_id"`
}

type Topic struct {
	Value string `json:"value"`
}

type Channel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IsChannel  bool   `json:"is_channel"`
	IsGroup    bool   `json:"is_group"`
	IsIM       bool   `json:"is_im"`
	IsMPIM     bool   `json:"is_mpim"`
	IsPrivate  bool   `json:"is_private"`
	IsArchived bool   `json:"is_archived"`
	IsMember   bool   `json:"is_member"`
	NumMembers int    `json:"num_members"`
	Created    int64  `json:"created"`
	Topic      Topic  `json:"topic"`
	Purpose    Topic  `json:"purpose"`
	User       string `json:"user"` // IM の相手ユーザー ID
}

// Kind は table 表示用にチャンネル種別を 1 語で返す(JSON には含めない導出値)。
func (c Channel) Kind() string {
	switch {
	case c.IsIM:
		return "im"
	case c.IsMPIM:
		return "mpim"
	case c.IsPrivate:
		return "private"
	default:
		return "public"
	}
}

type Reaction struct {
	Name  string   `json:"name"`
	Count int      `json:"count"`
	Users []string `json:"users,omitempty"`
}

// AttachmentField は attachment の fields[] の 1 要素。
type AttachmentField struct {
	Title string `json:"title,omitempty"`
	Value string `json:"value,omitempty"`
	Short bool   `json:"short,omitempty"`
}

// Attachment は legacy attachment 形式の本文。
// incoming webhook が投げるカードは text を空にして本文をここへ入れるため、
// これを読まないとメッセージが空に見える。
// 参照: https://api.slack.com/reference/messaging/attachments
type Attachment struct {
	Fallback   string            `json:"fallback,omitempty"`
	Color      string            `json:"color,omitempty"`
	Pretext    string            `json:"pretext,omitempty"`
	AuthorName string            `json:"author_name,omitempty"`
	Title      string            `json:"title,omitempty"`
	TitleLink  string            `json:"title_link,omitempty"`
	Text       string            `json:"text,omitempty"`
	Fields     []AttachmentField `json:"fields,omitempty"`
	Footer     string            `json:"footer,omitempty"`
}

// BlockText は Block Kit の text オブジェクト (plain_text | mrkdwn)。
type BlockText struct {
	Type string `json:"type,omitempty"`
	Text string `json:"text,omitempty"`
}

// BlockElement は context / actions / rich_text の要素。
// rich_text は要素が入れ子になるため Elements で再帰する。
type BlockElement struct {
	Type string `json:"type"`
	// text は文字列 (rich_text / context の mrkdwn) にも
	// オブジェクト (button 等の {type,text}) にもなるため、生の JSON で保持する。
	Text     json.RawMessage `json:"text,omitempty"`
	URL      string          `json:"url,omitempty"`
	Elements []BlockElement  `json:"elements,omitempty"`
}

// TextValue は element.text の 2 形式 (文字列 / オブジェクト) の両方から本文を取り出す。
func (e BlockElement) TextValue() string {
	if len(e.Text) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(e.Text, &s); err == nil {
		return s
	}
	var obj BlockText
	if err := json.Unmarshal(e.Text, &obj); err == nil {
		return obj.Text
	}
	return ""
}

// Block は Block Kit のブロック。
// 参照: https://api.slack.com/reference/block-kit/blocks
type Block struct {
	Type     string         `json:"type"`
	BlockID  string         `json:"block_id,omitempty"`
	Text     *BlockText     `json:"text,omitempty"`
	Fields   []BlockText    `json:"fields,omitempty"`
	Elements []BlockElement `json:"elements,omitempty"`
}

type Message struct {
	Type        string       `json:"type"`
	Subtype     string       `json:"subtype,omitempty"`
	User        string       `json:"user,omitempty"`
	BotID       string       `json:"bot_id,omitempty"`
	Username    string       `json:"username,omitempty"`
	Text        string       `json:"text"`
	TS          string       `json:"ts"`
	ThreadTS    string       `json:"thread_ts,omitempty"`
	ReplyCount  int          `json:"reply_count,omitempty"`
	Reactions   []Reaction   `json:"reactions,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Blocks      []Block      `json:"blocks,omitempty"`
}

// Author は table/text 表示向けに、user_id かボット名など表示可能な発信者を返す。
func (m Message) Author() string {
	switch {
	case m.Username != "":
		return m.Username
	case m.User != "":
		return m.User
	case m.BotID != "":
		return m.BotID
	default:
		return "-"
	}
}

// DisplayText は table/text 表示向けに本文を返す(JSON には含めない導出値)。
// text が空でも attachments / blocks に本文があるメッセージ(webhook のカード等)を空表示にしない。
func (m Message) DisplayText() string {
	return displayText(m.Text, m.Attachments, m.Blocks)
}

func displayText(text string, attachments []Attachment, blocks []Block) string {
	if strings.TrimSpace(text) != "" {
		return text
	}
	if s := attachmentsText(attachments); s != "" {
		return s
	}
	return blocksText(blocks)
}

func attachmentsText(attachments []Attachment) string {
	var parts []string
	for _, a := range attachments {
		var one []string
		for _, s := range []string{a.Pretext, a.AuthorName, a.Title, a.Text} {
			if strings.TrimSpace(s) != "" {
				one = append(one, s)
			}
		}
		for _, f := range a.Fields {
			switch {
			case f.Title != "" && f.Value != "":
				one = append(one, f.Title+": "+f.Value)
			case f.Title != "":
				one = append(one, f.Title)
			case f.Value != "":
				one = append(one, f.Value)
			}
		}
		if strings.TrimSpace(a.Footer) != "" {
			one = append(one, a.Footer)
		}
		// fallback は上記が 1 つも無いときだけ使う(本文の重複を避ける)。
		if len(one) == 0 && strings.TrimSpace(a.Fallback) != "" {
			one = append(one, a.Fallback)
		}
		parts = append(parts, one...)
	}
	return strings.Join(parts, "\n")
}

func blocksText(blocks []Block) string {
	var parts []string
	for _, b := range blocks {
		if b.Text != nil && strings.TrimSpace(b.Text.Text) != "" {
			parts = append(parts, b.Text.Text)
		}
		for _, f := range b.Fields {
			if strings.TrimSpace(f.Text) != "" {
				parts = append(parts, f.Text)
			}
		}
		elements := blockElementsText(b.Elements)
		// rich_text の要素は 1 文を構成する inline な断片なので、改行で割らずに連結する。
		if b.Type == "rich_text" {
			if joined := strings.Join(elements, ""); strings.TrimSpace(joined) != "" {
				parts = append(parts, joined)
			}
			continue
		}
		parts = append(parts, elements...)
	}
	return strings.Join(parts, "\n")
}

func blockElementsText(elements []BlockElement) []string {
	var parts []string
	for _, e := range elements {
		if s := e.TextValue(); strings.TrimSpace(s) != "" {
			parts = append(parts, s)
		}
		parts = append(parts, blockElementsText(e.Elements)...)
	}
	return parts
}

type UserProfile struct {
	DisplayName string `json:"display_name"`
	RealName    string `json:"real_name"`
}

type User struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	RealName string      `json:"real_name"`
	IsBot    bool        `json:"is_bot"`
	Deleted  bool        `json:"deleted"`
	Profile  UserProfile `json:"profile"`
}

// SearchMatch は search.messages の 1 件。
// Slack は attachments / blocks の本文も検索対象にするため、text が空のまま
// ヒットする(webhook のカード等)。本文は DisplayText で取り出す。
type SearchMatch struct {
	Type      string `json:"type"`
	User      string `json:"user"`
	Username  string `json:"username"`
	Text      string `json:"text"`
	TS        string `json:"ts"`
	Permalink string `json:"permalink"`
	Channel   struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"channel"`
	Attachments []Attachment `json:"attachments,omitempty"`
	Blocks      []Block      `json:"blocks,omitempty"`
}

// DisplayText は table/text 表示向けに本文を返す(JSON には含めない導出値)。
func (m SearchMatch) DisplayText() string {
	return displayText(m.Text, m.Attachments, m.Blocks)
}

// SearchResult は search.messages の messages 部分。
type SearchResult struct {
	Total   int           `json:"total"`
	Matches []SearchMatch `json:"matches"`
	Paging  struct {
		Count int `json:"count"`
		Total int `json:"total"`
		Page  int `json:"page"`
		Pages int `json:"pages"`
	} `json:"paging"`
}
