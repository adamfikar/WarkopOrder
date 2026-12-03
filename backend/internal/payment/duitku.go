package payment

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"warkoporder/internal/config"
)

type DuitkuClient struct {
	env           string
	mockMode      bool
	merchantCode  string
	apiKey        string
	paymentMethod string
	callbackURL   string
	returnURL     string
	httpClient    *http.Client
}

type DuitkuCreateRequest struct {
	MerchantOrderID string
	Amount          int64
	ProductDetails  string
	CustomerName    string
	ExpiryMinutes   int
	ReturnURL       string
}

type DuitkuCreateResponse struct {
	Reference  string          `json:"reference"`
	PaymentURL string          `json:"paymentUrl"`
	QRString   string          `json:"qrString"`
	Amount     string          `json:"amount"`
	StatusCode string          `json:"statusCode"`
	StatusMsg  string          `json:"statusMessage"`
	RawRequest json.RawMessage `json:"-"`
	RawBody    json.RawMessage `json:"-"`
}

type DuitkuStatusResponse struct {
	MerchantOrderID string `json:"merchantOrderId"`
	Reference       string `json:"reference"`
	Amount          string `json:"amount"`
	StatusCode      string `json:"statusCode"` // "00" = Success, "01" = Process, "02" = Cancelled/Expired
	StatusMessage   string `json:"statusMessage"`
}

func NewDuitkuClient(cfg config.Config) *DuitkuClient {
	return &DuitkuClient{
		env:           cfg.DuitkuEnv,
		mockMode:      cfg.DuitkuMockMode,
		merchantCode:  cfg.DuitkuMerchantCode,
		apiKey:        cfg.DuitkuAPIKey,
		paymentMethod: cfg.DuitkuPaymentMethod,
		callbackURL:   cfg.DuitkuCallbackURL,
		returnURL:     cfg.DuitkuReturnURL,
		httpClient:    &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *DuitkuClient) Env() string         { return c.env }
func (c *DuitkuClient) IsMockMode() bool    { return c.mockMode }
func (c *DuitkuClient) CallbackURL() string { return c.callbackURL }
func (c *DuitkuClient) MethodCode() string  { return c.paymentMethod }

func (c *DuitkuClient) baseAPIURL() string {
	if c.env == "production" {
		return "https://passport.duitku.com/webapi/api/merchant"
	}
	return "https://sandbox.duitku.com/webapi/api/merchant"
}

// InquirySignature computes Duitku v2 inquiry signature: MD5(merchantCode + merchantOrderId + paymentAmount + apiKey).
func InquirySignature(merchantCode, merchantOrderID string, amount int64, apiKey string) string {
	raw := merchantCode + merchantOrderID + strconv.FormatInt(amount, 10) + apiKey
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// CallbackSignature computes Duitku callback signature: MD5(merchantCode + amount + merchantOrderId + apiKey).
func CallbackSignature(merchantCode, amountStr, merchantOrderID, apiKey string) string {
	raw := merchantCode + amountStr + merchantOrderID + apiKey
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// StatusSignature computes Duitku transactionStatus signature: MD5(merchantCode + merchantOrderId + apiKey).
func StatusSignature(merchantCode, merchantOrderID, apiKey string) string {
	raw := merchantCode + merchantOrderID + apiKey
	sum := md5.Sum([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (c *DuitkuClient) VerifyCallbackSignature(merchantCode, amountStr, merchantOrderID, providedSig string) bool {
	if c.mockMode && c.apiKey == "" {
		expected := CallbackSignature("SANDBOX_MOCK", amountStr, merchantOrderID, "SANDBOX_MOCK_KEY")
		return subtle.ConstantTimeCompare([]byte(strings.ToLower(expected)), []byte(strings.ToLower(providedSig))) == 1
	}
	if merchantCode != c.merchantCode {
		return false
	}
	expected := CallbackSignature(c.merchantCode, amountStr, merchantOrderID, c.apiKey)
	return subtle.ConstantTimeCompare([]byte(strings.ToLower(expected)), []byte(strings.ToLower(providedSig))) == 1
}

func (c *DuitkuClient) ComputeSandboxTestSignature(amountStr, merchantOrderID string) (merchantCode string, sig string) {
	if c.mockMode && c.apiKey == "" {
		return "SANDBOX_MOCK", CallbackSignature("SANDBOX_MOCK", amountStr, merchantOrderID, "SANDBOX_MOCK_KEY")
	}
	return c.merchantCode, CallbackSignature(c.merchantCode, amountStr, merchantOrderID, c.apiKey)
}

func (c *DuitkuClient) CreateQRIS(ctx context.Context, req DuitkuCreateRequest) (DuitkuCreateResponse, error) {
	retURL := req.ReturnURL
	if retURL == "" {
		retURL = c.returnURL
	}
	custName := req.CustomerName
	if custName == "" {
		custName = "Pelanggan Warkop"
	}

	payload := map[string]any{
		"merchantCode":    c.merchantCode,
		"paymentAmount":   req.Amount,
		"paymentMethod":   c.paymentMethod,
		"merchantOrderId": req.MerchantOrderID,
		"productDetails":  req.ProductDetails,
		"customerVaName":  custName,
		"email":           "customer@warkoporder.local",
		"callbackUrl":     c.callbackURL,
		"returnUrl":       retURL,
		"expiryPeriod":    req.ExpiryMinutes,
		"signature":       InquirySignature(c.merchantCode, req.MerchantOrderID, req.Amount, c.apiKey),
	}
	reqBytes, _ := json.Marshal(payload)

	if c.mockMode {
		ref := "DSB-" + strings.ReplaceAll(req.MerchantOrderID, "WK-", "")
		qr := fmt.Sprintf("00020101021226660016ID.CO.DUITKU.WWW01189360050300000898740214%s0303UMI52045812530336054%02d%d5802ID5915WARKOP SANDBOX6007JAKARTA6304ABCD",
			ref, len(strconv.FormatInt(req.Amount, 10)), req.Amount)
		resp := DuitkuCreateResponse{
			Reference:  ref,
			PaymentURL: c.callbackURL + "?sandbox_ref=" + ref,
			QRString:   qr,
			Amount:     strconv.FormatInt(req.Amount, 10),
			StatusCode: "00",
			StatusMsg:  "SUCCESS (SANDBOX MOCK)",
			RawRequest: reqBytes,
		}
		respBytes, _ := json.Marshal(resp)
		resp.RawBody = respBytes
		return resp, nil
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseAPIURL()+"/v2/inquiry", bytes.NewReader(reqBytes))
	if err != nil {
		return DuitkuCreateResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return DuitkuCreateResponse{}, fmt.Errorf("duitku inquiry request: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return DuitkuCreateResponse{}, err
	}

	var parsed DuitkuCreateResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DuitkuCreateResponse{}, fmt.Errorf("parse duitku response (status %d): %w", httpResp.StatusCode, err)
	}
	parsed.RawRequest = reqBytes
	parsed.RawBody = body

	if httpResp.StatusCode >= 400 || (parsed.StatusCode != "" && parsed.StatusCode != "00") {
		msg := parsed.StatusMsg
		if msg == "" {
			msg = string(body)
		}
		return parsed, fmt.Errorf("duitku inquiry rejected (%s): %s", parsed.StatusCode, msg)
	}

	return parsed, nil
}

func (c *DuitkuClient) CheckStatus(ctx context.Context, merchantOrderID string) (DuitkuStatusResponse, error) {
	if c.mockMode {
		return DuitkuStatusResponse{
			MerchantOrderID: merchantOrderID,
			StatusCode:      "01",
			StatusMessage:   "PENDING (SANDBOX MOCK)",
		}, nil
	}

	payload := map[string]any{
		"merchantCode":    c.merchantCode,
		"merchantOrderId": merchantOrderID,
		"signature":       StatusSignature(c.merchantCode, merchantOrderID, c.apiKey),
	}
	reqBytes, _ := json.Marshal(payload)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseAPIURL()+"/transactionStatus", bytes.NewReader(reqBytes))
	if err != nil {
		return DuitkuStatusResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return DuitkuStatusResponse{}, fmt.Errorf("duitku status check: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return DuitkuStatusResponse{}, err
	}

	var parsed DuitkuStatusResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return DuitkuStatusResponse{}, err
	}
	return parsed, nil
}
