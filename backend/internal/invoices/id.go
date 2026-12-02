package invoices

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/url"
	"strings"
)

const (
	IDPrefix     = "INV-"
	IDAlphabet   = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"
	IDLen        = 8
	ExplorerBase = "https://explorer.blocknetcrypto.com"
)

// MintID generates a cryptographically random invoice ID like "INV-7K2M9P4Q".
func MintID() string {
	var b strings.Builder
	b.WriteString(IDPrefix)
	max := big.NewInt(int64(len(IDAlphabet)))
	for i := 0; i < IDLen; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand failed: " + err.Error())
		}
		b.WriteByte(IDAlphabet[n.Int64()])
	}
	return b.String()
}

// IsValidID validates an INV-XXXXXXXX identifier against the allowed alphabet.
func IsValidID(id string) bool {
	if len(id) != len(IDPrefix)+IDLen || !strings.HasPrefix(id, IDPrefix) {
		return false
	}
	for i := len(IDPrefix); i < len(id); i++ {
		if !strings.ContainsRune(IDAlphabet, rune(id[i])) {
			return false
		}
	}
	return true
}

func InvoiceURI(address string, amountAtomic int64, memo string) string {
	return fmt.Sprintf("blocknet://%s?amount=%s&memo=%s",
		address, FormatBNT(amountAtomic), url.QueryEscape(memo))
}

func BNTPayURL(displayHandle, address string, amountAtomic int64, memo string) string {
	target := address
	if displayHandle != "" {
		target = displayHandle
	}
	escapedTarget := strings.ReplaceAll(url.PathEscape(target), "%24", "$")
	return fmt.Sprintf("https://bntpay.com/%s?amount=%s&memo=%s",
		escapedTarget, FormatBNT(amountAtomic), url.QueryEscape(memo))
}

func ExplorerTxURL(txid string) string {
	return fmt.Sprintf("%s/tx/%s", ExplorerBase, txid)
}
