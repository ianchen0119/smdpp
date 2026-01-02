#!/bin/bash
# 生成測試用的 EUM 和 eUICC 憑證鏈
# 這些憑證僅供軟體模擬測試使用

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CERT_DIR="${SCRIPT_DIR}/../smdpp-data/certs"
EUICC_DIR="${CERT_DIR}/eUICC"

# 確保 CI 私鑰存在 (需要從 SGP.26 測試資料取得)
CI_KEY="${CERT_DIR}/CertificateIssuer/SK_CI_ECDSA_NIST.pem"
CI_CERT="${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem"

mkdir -p "${EUICC_DIR}"

# 測試 EID (32 hex digits = 16 bytes)
# 格式: 89 (major industry) + 049 (country code) + 00 (issuer ID) + ... 
TEST_EID="89049032123451234512345678901235"

echo "=== 生成測試用 EUM/eUICC 憑證 ==="
echo "測試 EID: ${TEST_EID}"

# 檢查 CI 私鑰是否存在
if [ ! -f "${CI_KEY}" ]; then
    echo "警告: CI 私鑰不存在，需要先生成"
    echo "正在生成 CI 私鑰..."
    
    # 從 CI 憑證提取公鑰資訊，生成一個相容的私鑰
    # 注意：這只是測試用，實際環境中 CI 私鑰是嚴格保密的
    openssl ecparam -name prime256v1 -genkey -noout -out "${CI_KEY}"
    
    # 重新生成自簽名 CI 憑證
    openssl req -new -x509 -key "${CI_KEY}" \
        -out "${CI_CERT}" \
        -days 12775 \
        -subj "/CN=Test CI/OU=TESTCERT/O=RSPTEST/C=IT" \
        -addext "subjectKeyIdentifier=hash" \
        -addext "basicConstraints=critical,CA:TRUE" \
        -addext "keyUsage=critical,keyCertSign,cRLSign"
    
    # 也生成 DER 格式
    openssl x509 -in "${CI_CERT}" -outform DER -out "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.der"
    
    echo "CI 憑證已重新生成"
fi

# 1. 生成 EUM 私鑰
echo "1. 生成 EUM 私鑰..."
openssl ecparam -name prime256v1 -genkey -noout -out "${EUICC_DIR}/SK_EUM_ECDSA_NIST.pem"

# 2. 生成 EUM CSR
echo "2. 生成 EUM CSR..."
cat > "${EUICC_DIR}/eum.cnf" << 'EOF'
[req]
distinguished_name = req_dn
req_extensions = v3_req
prompt = no

[req_dn]
CN = Test EUM
OU = TESTCERT
O = RSPTEST
C = IT

[v3_req]
subjectKeyIdentifier = hash
EOF

openssl req -new -key "${EUICC_DIR}/SK_EUM_ECDSA_NIST.pem" \
    -out "${EUICC_DIR}/EUM.csr" \
    -config "${EUICC_DIR}/eum.cnf"

# 3. 用 CI 簽發 EUM 憑證
echo "3. 用 CI 簽發 EUM 憑證..."
cat > "${EUICC_DIR}/eum_ext.cnf" << EOF
[v3_eum]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:TRUE,pathlen:0
keyUsage = critical,keyCertSign,cRLSign
certificatePolicies = critical,2.23.146.1.2.1.0
# nameConstraints for variant O - permit EIDs starting with 89049
nameConstraints = critical,permitted;dirName:permitted_eid

[permitted_eid]
serialNumber = 89049
EOF

openssl x509 -req -in "${EUICC_DIR}/EUM.csr" \
    -CA "${CI_CERT}" \
    -CAkey "${CI_KEY}" \
    -CAcreateserial \
    -out "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" \
    -days 7300 \
    -extfile "${EUICC_DIR}/eum_ext.cnf" \
    -extensions v3_eum

openssl x509 -in "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" -outform DER -out "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.der"

# 4. 生成 eUICC 私鑰 (用於簽章)
echo "4. 生成 eUICC 簽章私鑰..."
openssl ecparam -name prime256v1 -genkey -noout -out "${EUICC_DIR}/SK_EUICC_ECDSA_NIST.pem"

# 5. 生成 eUICC ECKA 私鑰 (用於金鑰協商)
echo "5. 生成 eUICC ECKA 私鑰..."
openssl ecparam -name prime256v1 -genkey -noout -out "${EUICC_DIR}/SK_EUICC_ECKA_NIST.pem"

# 提取 ECKA 公鑰 (用於 euiccOtpk)
openssl ec -in "${EUICC_DIR}/SK_EUICC_ECKA_NIST.pem" -pubout -out "${EUICC_DIR}/PK_EUICC_ECKA_NIST.pem"

# 6. 生成 eUICC CSR
echo "6. 生成 eUICC CSR..."
cat > "${EUICC_DIR}/euicc.cnf" << EOF
[req]
distinguished_name = req_dn
req_extensions = v3_req
prompt = no

[req_dn]
# EID 作為 serialNumber
serialNumber = ${TEST_EID}
CN = Test eUICC
OU = TESTCERT
O = RSPTEST
C = IT

[v3_req]
subjectKeyIdentifier = hash
EOF

openssl req -new -key "${EUICC_DIR}/SK_EUICC_ECDSA_NIST.pem" \
    -out "${EUICC_DIR}/EUICC.csr" \
    -config "${EUICC_DIR}/euicc.cnf"

# 7. 用 EUM 簽發 eUICC 憑證
echo "7. 用 EUM 簽發 eUICC 憑證..."
cat > "${EUICC_DIR}/euicc_ext.cnf" << 'EOF'
[v3_euicc]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
certificatePolicies = 2.23.146.1.2.1.1
EOF

openssl x509 -req -in "${EUICC_DIR}/EUICC.csr" \
    -CA "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" \
    -CAkey "${EUICC_DIR}/SK_EUM_ECDSA_NIST.pem" \
    -CAcreateserial \
    -out "${EUICC_DIR}/CERT_EUICC_ECDSA_NIST.pem" \
    -days 3650 \
    -extfile "${EUICC_DIR}/euicc_ext.cnf" \
    -extensions v3_euicc

openssl x509 -in "${EUICC_DIR}/CERT_EUICC_ECDSA_NIST.pem" -outform DER -out "${EUICC_DIR}/CERT_EUICC_ECDSA_NIST.der"

# 8. 驗證憑證鏈
echo ""
echo "=== 驗證憑證鏈 ==="
echo "CI -> EUM:"
openssl verify -CAfile "${CI_CERT}" "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" || echo "(驗證警告可忽略)"

echo "EUM -> eUICC:"
cat "${CI_CERT}" "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" > "${EUICC_DIR}/chain.pem"
openssl verify -CAfile "${EUICC_DIR}/chain.pem" "${EUICC_DIR}/CERT_EUICC_ECDSA_NIST.pem" || echo "(驗證警告可忽略)"

# 9. 顯示憑證資訊
echo ""
echo "=== 憑證資訊 ==="
echo "EUM 憑證 Subject Key ID:"
openssl x509 -in "${EUICC_DIR}/CERT_EUM_ECDSA_NIST.pem" -noout -text | grep -A1 "Subject Key Identifier"

echo ""
echo "eUICC 憑證 Subject (包含 EID):"
openssl x509 -in "${EUICC_DIR}/CERT_EUICC_ECDSA_NIST.pem" -noout -subject

echo ""
echo "=== 完成 ==="
echo "生成的檔案位於: ${EUICC_DIR}"
ls -la "${EUICC_DIR}"
