package identity

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/hhhh-wang/starpage/internal/platform/apperr"
)

// 原回执保留提交时的公开资料，账号名、范围备注及登录信息不以明文写入回执表。
type StoredAdminAccountCommand struct {
	ActorID    string    `json:"actorId"`
	RequestKey string    `json:"requestKey"`
	AdminID    string    `json:"adminId"`
	Operation  string    `json:"operation"`
	Digest     string    `json:"digest"`
	CreatedAt  time.Time `json:"createdAt"`
	Result     []byte    `json:"result"`
}

func (c *MFACipher) accountReceiptCipher() (cipher.AEAD, error) {
	if c == nil || len(c.digestKey) == 0 {
		return nil, errors.New("administrator receipt key is unavailable")
	}
	mac := hmac.New(sha256.New, c.digestKey)
	_, _ = mac.Write([]byte("starpage.admin.account.receipts.v1"))
	block, err := aes.NewCipher(mac.Sum(nil))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (r StoredAdminAccountCommand) additionalData() []byte {
	return []byte(r.ActorID + "\x00" + r.RequestKey + "\x00" + r.Digest)
}

func (c *MFACipher) SealAdminAccountReceipt(actorID, digest string, result AdminAccountReceipt) (StoredAdminAccountCommand, error) {
	stored := StoredAdminAccountCommand{
		ActorID: actorID, RequestKey: result.RequestKey, Digest: digest,
		AdminID: result.AdminID, Operation: result.Operation, CreatedAt: result.CreatedAt,
	}
	aead, err := c.accountReceiptCipher()
	if err != nil {
		return stored, err
	}
	data, err := json.Marshal(result)
	if err != nil {
		return stored, err
	}
	stored.Result = aead.Seal(nil, nil, data, stored.additionalData())
	return stored, nil
}

func (c *MFACipher) OpenAdminAccountReceipt(actorID, key string, stored StoredAdminAccountCommand) (*AdminAccountReceipt, error) {
	invalid := apperr.New(503, 1507, "管理员账号原回执暂时无法核对")
	if stored.ActorID != actorID || stored.RequestKey != key || stored.AdminID == "" || len(stored.Digest) != 64 {
		return nil, invalid
	}
	aead, err := c.accountReceiptCipher()
	if err != nil {
		return nil, invalid
	}
	data, err := aead.Open(nil, nil, stored.Result, stored.additionalData())
	if err != nil {
		return nil, invalid
	}
	var result AdminAccountReceipt
	if json.Unmarshal(data, &result) != nil || result.RequestKey != key || result.Operation != stored.Operation ||
		result.AdminID != stored.AdminID || result.Admin.ID != stored.AdminID || !result.CreatedAt.Equal(stored.CreatedAt) {
		return nil, invalid
	}
	return &result, nil
}
