package payments

import (
	"context"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"p11.local/compute/internal/outbox"
	"p11.local/compute/shared/money"
	"p11.local/compute/shared/strictjson"
	"strings"
	"time"
)

func hashAccount(v string) string { return outbox.Digest([]byte("P11/FINANCE/ACCOUNT/1\x00" + v)) }

type financeReceiptEnvelope struct {
	Profile, Key, Batch, IntentHash, Kind, Method, Evidence string
	Generation                                              int64
	Nonce, Ciphertext                                       []byte
	Amount                                                  money.Fen
	Observed                                                time.Time
}

func financeReceiptAAD(v financeReceiptEnvelope) []byte {
	v.Nonce = nil
	v.Ciphertext = nil
	raw, _ := json.Marshal(v)
	return raw
}
func (v *Vault) sealFinanceReceipt(i SellerFinanceIntent, generation int64, o financeObservation) ([]byte, error) {
	if v == nil || generation < 1 || o.receipt == nil || o.intentHash != i.Digest() || !hashPattern.MatchString(o.evidence) || o.observed.IsZero() {
		return nil, ErrProof
	}
	o.receipt.mu.Lock()
	defer o.receipt.mu.Unlock()
	if o.receipt.closed || len(o.receipt.raw) < 2 || len(o.receipt.raw) > MaximumChannelResponse {
		return nil, ErrProof
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.closed {
		return nil, ErrProof
	}
	block, e := aes.NewCipher(v.keys[v.active])
	if e != nil {
		return nil, ErrProof
	}
	a, e := cipher.NewGCM(block)
	if e != nil {
		return nil, ErrProof
	}
	r := financeReceiptEnvelope{Profile: "P11_SELLER_FINANCE_SIGNED_RECEIPT_1", Key: v.active, Batch: i.Batch, IntentHash: i.Digest(), Kind: o.kind, Method: o.method, Evidence: o.evidence, Generation: generation, Amount: o.amount, Observed: o.observed.UTC()}
	r.Nonce = make([]byte, a.NonceSize())
	if _, e = rand.Read(r.Nonce); e != nil {
		return nil, ErrProof
	}
	r.Ciphertext = a.Seal(nil, r.Nonce, o.receipt.raw, financeReceiptAAD(r))
	defer clear(r.Ciphertext)
	return json.Marshal(r)
}
func (v *Vault) openFinanceReceipt(i SellerFinanceIntent, generation int64, encoded []byte) ([]byte, error) {
	if v == nil || len(encoded) > 100000 {
		return nil, ErrProof
	}
	var r financeReceiptEnvelope
	if strictjson.Decode(encoded, &r, 100000) != nil || r.Profile != "P11_SELLER_FINANCE_SIGNED_RECEIPT_1" || r.Batch != i.Batch || r.IntentHash != i.Digest() || r.Generation != generation || !hashPattern.MatchString(r.Evidence) || len(r.Nonce) != 12 || len(r.Ciphertext) < 18 || len(r.Ciphertext) > MaximumChannelResponse+16 {
		return nil, ErrProof
	}
	defer clear(r.Ciphertext)
	v.mu.RLock()
	defer v.mu.RUnlock()
	if v.closed {
		return nil, ErrProof
	}
	b, e := aes.NewCipher(v.keys[r.Key])
	if e != nil {
		return nil, ErrProof
	}
	a, e := cipher.NewGCM(b)
	if e != nil {
		return nil, ErrProof
	}
	raw, e := a.Open(nil, r.Nonce, r.Ciphertext, financeReceiptAAD(r))
	if e != nil {
		return nil, ErrProof
	}
	return raw, nil
}
func verifyFinanceArchive(raw []byte, method, digest string, key *rsa.PublicKey) (map[string]json.RawMessage, error) {
	var envelope map[string]json.RawMessage
	if key == nil || strictjson.Decode(raw, &envelope, MaximumChannelResponse) != nil || len(envelope) != 2 {
		return nil, ErrProof
	}
	node := envelope[strings.ReplaceAll(method, ".", "_")+"_response"]
	var signature string
	if len(node) < 2 || node[0] != '{' || json.Unmarshal(envelope["sign"], &signature) != nil {
		return nil, ErrProof
	}
	sig, e := base64.StdEncoding.Strict().DecodeString(signature)
	defer clear(sig)
	h := sha256.Sum256(node)
	if e != nil || hex.EncodeToString(h[:]) != digest || rsa.VerifyPKCS1v15(key, crypto.SHA256, h[:], sig) != nil {
		return nil, ErrProof
	}
	var fields map[string]json.RawMessage
	var code string
	if strictjson.Decode(node, &fields, MaximumChannelResponse) != nil || json.Unmarshal(fields["code"], &code) != nil || code != "10000" {
		return nil, ErrProof
	}
	return fields, nil
}
func (s *SellerFinanceService) financeRefundsTx(ctx context.Context, tx pgx.Tx, o machineOrder, p machineRecord) ([]financeRefund, error) {
	rows, e := tx.Query(ctx, `SELECT f.id FROM p11.refunds f WHERE f.payment_id=$1 AND f.state='SUCCEEDED' ORDER BY f.id LIMIT 5001`, p.Intent.Scope.Payment)
	if e != nil {
		return nil, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return nil, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	if len(ids) > 5000 || len(ids) > 0 && s.refunds == nil {
		return nil, ErrProof
	}
	result := []financeRefund{}
	for _, id := range ids {
		_, r, e := loadRefundTx(ctx, tx, id)
		if e != nil || r.Intent.Scope.Original != p.Intent.Scope || r.Snapshot.State != "SUCCEEDED" {
			return nil, ErrProof
		}
		reg, _, e := s.refunds.registration(r)
		if e != nil {
			return nil, e
		}
		var encoded []byte
		var hash, evidence string
		e = tx.QueryRow(ctx, `SELECT x.encrypted_raw,x.encrypted_digest,x.evidence_hash FROM p11.refund_machine_receipts x JOIN p11.refund_machine_contexts c ON c.refund_id=x.refund_id AND c.last_receipt_id=x.id WHERE x.refund_id=$1 AND x.kind='REFUND_CONFIRMED' AND x.method=$2 AND x.scope_hash=$3 AND x.intent_digest=$4`, id, refundQueryMethod, r.Intent.Scope.Digest(), r.Intent.Digest()).Scan(&encoded, &hash, &evidence)
		if e != nil {
			return nil, ErrProof
		}
		if outbox.Digest(encoded) != hash {
			clear(encoded)
			return nil, ErrProof
		}
		raw, e := s.machine.receipts.OpenRefundReceipt(r.Intent, encoded)
		clear(encoded)
		if e != nil {
			return nil, e
		}
		fields, e := verifyFinanceArchive(raw, refundQueryMethod, evidence, reg.Channel.channel.public)
		clear(raw)
		if e != nil {
			return nil, e
		}
		expected := map[string]string{"trade_no": r.Intent.OriginalTrade, "out_trade_no": p.Intent.Scope.OutTradeNo, "out_request_no": r.Intent.Scope.OriginalRequestKey, "refund_status": "REFUND_SUCCESS"}
		for key, want := range expected {
			var got string
			if json.Unmarshal(fields[key], &got) != nil || got != want {
				return nil, ErrProof
			}
		}
		for key, want := range map[string]moneyFenAlias{"refund_amount": moneyFenAlias(r.Intent.Amount), "total_amount": moneyFenAlias(p.Snapshot.Amount)} {
			var value string
			if json.Unmarshal(fields[key], &value) != nil {
				return nil, ErrProof
			}
			fen, e := parseRefundYuan(value, false)
			if e != nil || moneyFenAlias(fen) != want {
				return nil, ErrProof
			}
		}
		result = append(result, financeRefund{ID: id, Evidence: evidence, Amount: r.Intent.Amount})
	}
	return result, nil
}

// A private integer alias keeps this archive parser independent of float or
// user supplied currency arithmetic.
type moneyFenAlias int64
