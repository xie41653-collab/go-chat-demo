package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"gorm.io/gorm"

	accountmodel "example.com/base/internal/auth/model"
	"example.com/base/internal/chat/model"
	"example.com/base/pkg/errs"
	basemodel "example.com/base/pkg/model"
	"example.com/base/pkg/types"
)

// Repository 在消费端描述聊天持久化契约。
type Repository interface {
	CountUsers(context.Context, []types.BigInt) (int64, error)
	Create(context.Context, *model.Conversation, []types.BigInt) (*model.Conversation, error)
	Get(context.Context, types.BigInt, types.BigInt) (*model.Conversation, error)
	Page(context.Context, types.BigInt, *model.Query) ([]model.Conversation, int64, error)
	Members(context.Context, types.BigInt, types.BigInt) ([]accountmodel.UserVO, error)
	AddMembers(context.Context, types.BigInt, types.BigInt, []types.BigInt) error
	Leave(context.Context, types.BigInt, types.BigInt) error
	Send(context.Context, types.BigInt, types.BigInt, *model.MessageForm) (*model.Message, []types.BigInt, bool, error)
	History(context.Context, types.BigInt, types.BigInt, *model.HistoryQuery) ([]model.Message, error)
}

// Publisher 将已提交消息投递给在线成员。
type Publisher interface {
	Publish([]types.BigInt, model.Event)
}

// Service 管理会话规则，不依赖 Gin 或 WebSocket。
type Service struct {
	repo      Repository
	publisher Publisher
	sendMu    sync.Mutex
}

// NewService 注入存储与实时事件出口。
func NewService(repo Repository, publisher Publisher) *Service {
	return &Service{repo: repo, publisher: publisher}
}
func translate(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errs.Forbidden()
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return errs.Conflict()
	}
	return err
}
func conversationVO(v *model.Conversation) model.ConversationVO {
	return model.ConversationVO{ID: v.ID, Kind: v.Kind, Name: v.Name, OwnerID: v.OwnerID}
}
func messageVO(v *model.Message) model.MessageVO {
	return model.MessageVO{ID: v.ID, ConversationID: v.ConversationID, SenderID: v.SenderID, ClientID: v.ClientID, Content: v.Content, CreateTime: v.CreateTime}
}
func unique(ids []types.BigInt) []types.BigInt {
	set := make(map[types.BigInt]bool)
	out := make([]types.BigInt, 0, len(ids))
	for _, id := range ids {
		if !set[id] {
			set[id] = true
			out = append(out, id)
		}
	}
	return out
}
func (s *Service) validateUsers(ctx context.Context, ids []types.BigInt) error {
	n, err := s.repo.CountUsers(ctx, ids)
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return errs.BadRequest("成员包含不存在或已禁用的用户")
	}
	return nil
}

// CreateDirect 规范化双方 ID，重复发起始终复用同一会话。
func (s *Service) CreateDirect(ctx context.Context, user types.BigInt, f *model.DirectForm) (*model.ConversationVO, error) {
	if f.PeerID == user {
		return nil, errs.BadRequest("不能与自己创建单聊")
	}
	ids := []types.BigInt{user, f.PeerID}
	if err := s.validateUsers(ctx, ids); err != nil {
		return nil, err
	}
	a, b := user, f.PeerID
	if a > b {
		a, b = b, a
	}
	key := fmt.Sprintf("%d:%d", a, b)
	room, err := s.repo.Create(ctx, &model.Conversation{Kind: model.Direct, OwnerID: a, DirectKey: &key}, ids)
	if err != nil {
		return nil, err
	}
	out := conversationVO(room)
	return &out, nil
}

// CreateGroup 将创建者加入邀请名单并设为群主。
func (s *Service) CreateGroup(ctx context.Context, user types.BigInt, f *model.GroupForm) (*model.ConversationVO, error) {
	name := strings.TrimSpace(f.Name)
	if name == "" {
		return nil, errs.BadRequest("群名称不能为空")
	}
	ids := unique(append([]types.BigInt{user}, f.MemberIDs...))
	if len(ids) < 2 {
		return nil, errs.BadRequest("群聊至少需要两名不同用户")
	}
	if err := s.validateUsers(ctx, ids); err != nil {
		return nil, err
	}
	room, err := s.repo.Create(ctx, &model.Conversation{Kind: model.Group, Name: name, OwnerID: user}, ids)
	if err != nil {
		return nil, err
	}
	out := conversationVO(room)
	return &out, nil
}

// Page 仅列出本人加入的会话。
func (s *Service) Page(ctx context.Context, user types.BigInt, q *model.Query) (*basemodel.PagedData[model.ConversationVO], error) {
	list, total, err := s.repo.Page(ctx, user, q)
	if err != nil {
		return nil, err
	}
	out := make([]model.ConversationVO, 0, len(list))
	for i := range list {
		out = append(out, conversationVO(&list[i]))
	}
	return &basemodel.PagedData[model.ConversationVO]{List: out, Total: total, PageNum: q.PageNum, PageSize: q.PageSize}, nil
}

// Members 拒绝非成员读取名单。
func (s *Service) Members(ctx context.Context, id, user types.BigInt) ([]accountmodel.UserVO, error) {
	list, err := s.repo.Members(ctx, id, user)
	return list, translate(err)
}

// AddMembers 只有群主可以邀请用户。
func (s *Service) AddMembers(ctx context.Context, id, user types.BigInt, f *model.MembersForm) error {
	room, err := s.repo.Get(ctx, id, user)
	if err != nil {
		return translate(err)
	}
	if room.Kind != model.Group || room.OwnerID != user {
		return errs.Forbidden()
	}
	ids := unique(f.UserIDs)
	if err := s.validateUsers(ctx, ids); err != nil {
		return err
	}
	return translate(s.repo.AddMembers(ctx, id, user, ids))
}

// Leave 第一版禁止群主退群，避免产生无人管理的群。
func (s *Service) Leave(ctx context.Context, id, user types.BigInt) error {
	room, err := s.repo.Get(ctx, id, user)
	if err != nil {
		return translate(err)
	}
	if room.Kind != model.Group {
		return errs.BadRequest("单聊不支持退群")
	}
	if room.OwnerID == user {
		return errs.BadRequest("群主暂不支持退群")
	}
	return translate(s.repo.Leave(ctx, id, user))
}

// Send 先保存再推送，重试相同客户端消息 ID 不重复写入和广播。
func (s *Service) Send(ctx context.Context, id, user types.BigInt, f *model.MessageForm) (*model.MessageVO, error) {
	content := strings.TrimSpace(f.Content)
	if content == "" || !utf8.ValidString(content) || utf8.RuneCountInString(content) > 2000 {
		return nil, errs.BadRequest("消息须为 1 至 2000 个有效字符")
	}
	if len(f.ClientID) < 1 || len(f.ClientID) > 64 {
		return nil, errs.BadRequest("客户端消息 ID 长度须为 1 至 64 字节")
	}
	for _, ch := range f.ClientID {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '_') {
			return nil, errs.BadRequest("客户端消息 ID 仅允许字母、数字、横线和下划线")
		}
	}
	// 单实例串行化提交和发布，保证在线事件与已提交消息顺序一致。
	s.sendMu.Lock()
	defer s.sendMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	input := *f
	input.Content = content
	message, recipients, created, err := s.repo.Send(ctx, id, user, &input)
	if err != nil {
		return nil, translate(err)
	}
	if message.ConversationID != id || message.Content != content {
		return nil, &errs.AppError{Code: "A0409", Msg: "客户端消息 ID 已用于其他消息", HTTPStatus: 409}
	}
	out := messageVO(message)
	if created {
		s.publisher.Publish(recipients, model.Event{Type: "message", Data: out})
	}
	return &out, nil
}

// History 返回旧消息倒序或新消息正序，并提供继续翻页游标。
func (s *Service) History(ctx context.Context, id, user types.BigInt, q *model.HistoryQuery) (*model.HistoryVO, error) {
	if q.BeforeID > 0 && q.AfterID > 0 {
		return nil, errs.BadRequest("beforeId 与 afterId 不能同时使用")
	}
	list, err := s.repo.History(ctx, id, user, q)
	if err != nil {
		return nil, translate(err)
	}
	more := len(list) > q.Limit
	if more {
		list = list[:q.Limit]
	}
	cursor := q.BeforeID
	if q.AfterID > 0 {
		cursor = q.AfterID
	}
	out := &model.HistoryVO{List: make([]model.MessageVO, 0, len(list)), HasMore: more, NextCursor: types.BigInt(cursor)}
	for i := range list {
		out.List = append(out.List, messageVO(&list[i]))
	}
	if len(out.List) > 0 {
		out.NextCursor = out.List[len(out.List)-1].ID
	}
	return out, nil
}
