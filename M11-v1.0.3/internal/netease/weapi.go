// SPDX-License-Identifier: AGPL-3.0-only
package netease

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
)

// The public web client key used by the message and profile endpoints.
var webAPIKey = sync.OnceValue(func() *rsa.PublicKey {
	block, _ := pem.Decode([]byte(`-----BEGIN PUBLIC KEY-----
MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDgtQn2JZ34ZC28NWYpAUd98iZ3
7BUrX/aKzmFbt7clFSs6sXqHauqKWqdtLkF2KexO40H1YTX8z2lSgBBOAxLsvakl
V8k4cBFK9snQXE9/DDaFt6Rr7iVZMldczhC0JNgTz+SHXT6CBHuX3e9SdB1Ua44
oncaTWz7OBGLbCiK45wIDAQAB
-----END PUBLIC KEY-----`))
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		panic(err)
	}
	return key.(*rsa.PublicKey)
})

func webAPICBC(b []byte, key string) []byte {
	block, _ := aes.NewCipher([]byte(key))
	n := aes.BlockSize - len(b)%aes.BlockSize
	padded := append(b, bytes.Repeat([]byte{byte(n)}, n)...)
	cipher.NewCBCEncrypter(block, []byte("0102030405060708")).CryptBlocks(padded, padded)
	return []byte(base64.StdEncoding.EncodeToString(padded))
}

func webAPI(path string, data map[string]any, out any) error {
	client := httpClient
	req, err := webAPIRequest(webCookies(client), path, data, false)
	if err != nil {
		return err
	}
	return doWithClient(client, req, out)
}

func webCookies(client *http.Client) []*http.Cookie {
	if client.Jar == nil {
		return nil
	}
	return client.Jar.Cookies(siteURL)
}

func weapiPost(path string, data map[string]any, out any) error {
	return webAPIWith(webCookies(httpClient), path, data, out)
}

func webAPIRequest(cookies []*http.Cookie, path string, data map[string]any, explicitCSRF bool) (*http.Request, error) {
	if data == nil {
		data = make(map[string]any)
	}
	csrf := ""
	for _, c := range cookies {
		if c.Name == "__csrf" {
			csrf = c.Value
			break
		}
	}
	data["csrf_token"] = csrf
	body, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	var raw [8]byte
	_, err = rand.Read(raw[:])
	if err != nil {
		return nil, err
	}
	secret := fmt.Sprintf("%x", raw)
	encrypted := webAPICBC(webAPICBC(body, "0CoJUm6Qyw8W8jud"), secret)
	reversed := []byte(secret)
	slices.Reverse(reversed)
	key := webAPIKey()
	k := new(big.Int).Exp(new(big.Int).SetBytes(reversed), big.NewInt(int64(key.E)), key.N)
	form := url.Values{"params": {string(encrypted)}, "encSecKey": {fmt.Sprintf("%0*x", key.Size()*2, k)}}
	u := apiBase + "/weapi/" + strings.TrimPrefix(path, "/api/")
	if explicitCSRF {
		u += "?" + url.Values{"csrf_token": {csrf}}.Encode()
	}
	req, err := http.NewRequest(http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req, nil
}

// webAPIWith uses the captured session and never applies late response cookies.
func webAPIWith(cookies []*http.Cookie, path string, data map[string]any, out any) error {
	req, err := webAPIRequest(cookies, path, data, true)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Origin", apiBase)
	req.Header.Set("Referer", apiBase+"/")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	client := *httpClient
	client.Jar = nil
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("netease: %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}
