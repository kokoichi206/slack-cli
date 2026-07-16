package slack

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

type Message struct {
	Type       string     `json:"type"`
	Subtype    string     `json:"subtype,omitempty"`
	User       string     `json:"user,omitempty"`
	BotID      string     `json:"bot_id,omitempty"`
	Username   string     `json:"username,omitempty"`
	Text       string     `json:"text"`
	TS         string     `json:"ts"`
	ThreadTS   string     `json:"thread_ts,omitempty"`
	ReplyCount int        `json:"reply_count,omitempty"`
	Reactions  []Reaction `json:"reactions,omitempty"`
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
