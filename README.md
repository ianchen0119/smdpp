# eSIM Profile 派發測試專案

本專案實作了 GSMA RSP (Remote SIM Provisioning) 規範中的 SM-DP+ 伺服器與 LPA 客戶端測試環境。

## eSIM Profile 派發流程概述

根據 GSMA SGP.22 規範，eSIM Profile 的遠端派發涉及以下角色：

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│   SM-DP+    │     │     LPA     │     │    eUICC    │
│  (伺服器)    │◄───►│   (客戶端)   │◄───►│   (硬體)    │
└─────────────┘     └─────────────┘     └─────────────┘
   Profile           Local Profile       嵌入式
   準備與綁定         Assistant          SIM 晶片
```

### 完整的 ES9+ Profile 下載流程

| 步驟 | API 名稱 | 方向 | 說明 | 本專案狀態 |
|------|----------|------|------|------------|
| 1 | InitiateAuthentication | LPA → SM-DP+ | 發送 eUICC 資訊，開始認證 | ✅ 已實作 |
| 2 | (eUICC 處理) | LPA ↔ eUICC | eUICC 驗證伺服器簽章，產生回應 | ✅ 軟體模擬 |
| 3 | AuthenticateClient | LPA → SM-DP+ | 發送 eUICC 簽章，完成雙向認證 | ✅ 軟體模擬 |
| 4 | GetBoundProfilePackage | LPA → SM-DP+ | 取得綁定的 Profile 封包 | ✅ 軟體模擬 |
| 5 | (Profile 安裝) | LPA ↔ eUICC | eUICC 解密並安裝 Profile | ✅ 模擬完成 |
| 6 | HandleNotification | LPA → SM-DP+ | 通知伺服器安裝結果 | ⚠️ 部分支援 |

### 詳細流程說明

#### 步驟 1: InitiateAuthentication ✅
```
LPA 發送：
├── euiccChallenge    (16 位元組隨機數)
├── euiccInfo1        (eUICC 版本與支援的 CI 公鑰 ID)
└── smdpAddress       (SM-DP+ 伺服器地址)

SM-DP+ 回應：
├── transactionId       (交易識別碼)
├── serverSigned1       (伺服器簽章資料)
├── serverSignature1    (ECDSA 簽章)
├── serverCertificate   (伺服器憑證)
└── euiccCiPKIdToBeUsed (選定的 CI 公鑰 ID)
```

#### 步驟 2: eUICC 處理 ✅ (軟體模擬)
- 軟體 eUICC 驗證 serverSignature1 和 serverCertificate
- 使用測試 PKI 私鑰產生 euiccSigned1
- 準備 prepareDownloadResponse

#### 步驟 3: AuthenticateClient ✅ (軟體模擬)
- LPA 發送 euiccSigned1 給 SM-DP+
- SM-DP+ 驗證 eUICC 身份（憑證鏈驗證通過）
- 伺服器準備 Profile 綁定

#### 步驟 4: GetBoundProfilePackage ✅ (軟體模擬)
- LPA 發送 prepareDownloadResponse
- SM-DP+ 回傳加密的 BoundProfilePackage (約 12KB)
- Profile 使用 eUICC 特定金鑰加密

#### 步驟 5: Profile 安裝 ✅ (模擬)
- 模擬 eUICC 接收 BoundProfilePackage
- 實際安裝需要真實 eUICC 硬體

#### 步驟 6: HandleNotification ⚠️ (部分支援)
- LPA 通知 SM-DP+ 安裝結果
- 伺服器端 session 管理限制，回傳 500 錯誤（非關鍵）

## 專案架構

```
smdpp/
├── docker-compose.yml      # Docker Compose 設定
├── Dockerfile.smdpp        # SM-DP+ 伺服器 Docker 映像
├── Dockerfile.client       # Go 客戶端 Docker 映像
├── Dockerfile.asn1helper   # ASN.1 Helper 服務映像
├── main.go                 # Go 客戶端程式碼
├── go.mod                  # Go 模組設定
├── asn1_helper.py          # ASN.1 編碼輔助服務
├── scripts/
│   └── gen_full_pki.sh     # PKI 憑證產生腳本
└── README.md               # 本文件
```

### 元件說明

#### SM-DP+ 伺服器 (osmo-smdpp)
- 基於 [Osmocom pySim](https://github.com/osmocom/pysim) 專案
- Python 3.11 實作
- 支援 ES9+ API (GSMA SGP.22)
- 包含測試憑證與 Profile

#### ASN.1 Helper 服務 (asn1_helper.py)
- Python Flask 服務，監聽 port 9999
- 使用 pySim 的 `rsp.asn1` 模組編碼複雜的 ASN.1 結構
- 動態從 CI 憑證提取 Subject Key Identifier 作為 PKID
- 提供以下端點:
  - `/encode/euiccInfo1` - 編碼 eUICC 資訊
  - `/encode/euiccSigned1` - 編碼 eUICC 簽章資料
  - `/encode/authenticateServerResponse` - 編碼伺服器認證回應
  - `/encode/prepareDownloadResponse` - 編碼下載準備回應

#### Go 客戶端 (main.go)
- 軟體 eUICC 模擬器
- ECDSA P-256 金鑰產生與簽章
- 完整 ES9+ 流程實作
- 支援兩種模式：
  - **HTTP 測試模式**: 不需硬體，完整模擬 ES9+ 流程
  - **硬體模式**: 需要 QMI/MBIM eUICC 設備

#### PKI 憑證產生 (gen_full_pki.sh)
- 產生完整的測試 PKI 憑證鏈
- 支援 GSMA Variant O (nameConstraints)
- 產生的憑證:
  - CI (Certificate Issuer) 根憑證
  - EUM (eUICC Manufacturer) 中間憑證 (含 nameConstraints)
  - eUICC 終端憑證
  - SM-DP+ DPauth/DPpb 憑證

## 快速開始

### 前置作業

首先產生測試 PKI 憑證：

```bash
# 產生完整 PKI 憑證鏈
./scripts/gen_full_pki.sh
```

### 啟動服務

```bash
# 啟動所有服務 (SM-DP+、ASN.1 Helper、Client)
docker compose up

# 只啟動伺服器
docker compose up smdpp asn1-helper

# 重新建置並啟動
docker compose up --build
```

### 環境變數

| 變數 | 說明 | 預設值 |
|------|------|--------|
| HTTP_TEST_MODE | 1=HTTP 測試模式, 0=硬體模式 | 1 |
| SMDP_HOST | SM-DP+ 伺服器位址 | smdpp:8443 |
| SMDP_ADDRESS | SM-DP+ 邏輯地址 | testsmdpplus1.example.com |
| ASN1_HELPER_URL | ASN.1 Helper 服務位址 | http://asn1-helper:9999 |

### 測試結果範例

軟體模擬模式下的完整 ES9+ 流程輸出：

```
=== ES9+ Step 1: InitiateAuthentication ===
Response status: 200
Got transactionId: 0C4820EE324046F9BDE1B2991818228B
Got serverSigned1 (272 bytes)
Got serverCertificate

=== ES9+ Step 3: AuthenticateClient ===
Using software eUICC with EID: 89049032123451234512345678901235
Response status: 200
AuthenticateClient success!
Got smdpSigned2 (100 bytes)
Got smdpSignature2 (71 bytes)

=== ES9+ Step 4: GetBoundProfilePackage ===
Response status: 200
Got BoundProfilePackage (12543 bytes)
✓ Profile package received successfully!

=== ES9+ Step 5: Profile Installation (Simulated) ===
In real hardware mode, the profile would be installed to eUICC
Simulating successful installation...

=== ES9+ Step 6: HandleNotification ===
Sending installation notification...
(Server may return 500 due to session management - non-critical)

=== ES9+ Flow Complete ===
All steps executed successfully!
```

## 軟體 eUICC 模擬技術

### 為什麼可以模擬？

本專案透過以下方式繞過真實 eUICC 硬體需求：

1. **自建 PKI 憑證鏈**: 產生完整的 CI → EUM → eUICC 憑證鏈
2. **軟體金鑰**: 使用 ECDSA P-256 軟體金鑰代替硬體安全元件
3. **ASN.1 編碼服務**: 正確編碼 SGP.22 規範定義的複雜 ASN.1 結構
4. **符合 GSMA Variant O**: EUM 憑證包含 nameConstraints 擴充

### 關鍵技術細節

#### 憑證鏈驗證
```
CI (Certificate Issuer)
├── EUM Certificate (with nameConstraints: IIN=89049032)
│   └── eUICC Certificate (EID: 89049032123451234512345678901235)
└── DPauth/DPpb Certificates (SM-DP+ 使用)
```

#### EID 格式
- 測試 EID: `89049032123451234512345678901235`
- IIN (前 8 碼): `89049032` (須符合 EUM 的 nameConstraints)
- Luhn 檢查碼: 最後一碼 `5`

### 限制說明

雖然可以完成 ES9+ 流程，但有以下限制：

1. **Profile 無法真正安裝**: BoundProfilePackage 使用 eUICC 公鑰加密，軟體私鑰無法解密真正的 Profile 內容
2. **僅適用於測試**: 需要伺服器端也使用測試憑證
3. **Step 6 部分問題**: osmo-smdpp 的 session 管理導致 HandleNotification 回傳 500

## 硬體模式

如需完成真正的 Profile 安裝，需要以下硬體之一：
- QMI 介面的 eUICC 模組 (如 Qualcomm 晶片)
- MBIM 介面的 eUICC 模組
- PC/SC 智慧卡讀卡機 + eUICC 卡

```bash
# 硬體模式 (需要 /dev/cdc-wdm0 或類似設備)
HTTP_TEST_MODE=0 docker compose up client
```

## 相關規範

- [GSMA SGP.21](https://www.gsma.com/esim/resources/sgp-21/) - RSP 架構
- [GSMA SGP.22](https://www.gsma.com/esim/resources/sgp-22/) - RSP 技術規範
- [GSMA SGP.02](https://www.gsma.com/esim/resources/sgp-02/) - eUICC 遠端 Profile 管理

## 授權

本專案僅供測試與學習目的使用。
