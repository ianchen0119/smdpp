#!/bin/bash
# 生成完整的測試 PKI (CI -> EUM -> eUICC, CI -> SM-DP+)
# 這會替換所有現有的測試憑證

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CERT_DIR="${SCRIPT_DIR}/../smdpp-data/certs"
WORK_DIR="${SCRIPT_DIR}/../smdpp-data/pki_work"

# 清理並建立工作目錄
rm -rf "${WORK_DIR}"
mkdir -p "${WORK_DIR}"

# 清理舊的生成檔案
rm -rf "${CERT_DIR}/eUICC"
mkdir -p "${CERT_DIR}/eUICC"

# 測試 EID
TEST_EID="89049032123451234512345678901235"

echo "=== 生成完整測試 PKI ==="
echo "測試 EID: ${TEST_EID}"
echo ""

# === 1. 生成 CI (Certificate Issuer) 私鑰和憑證 ===
echo "1. 生成 CI 私鑰和憑證..."

# 生成 CI 私鑰 (保存在工作目錄)
openssl ecparam -name prime256v1 -genkey -noout -out "${WORK_DIR}/SK_CI.pem"

# 生成 CI 憑證配置
cat > "${WORK_DIR}/ci_v3.cnf" << 'EOF'
[req]
distinguished_name = req_dn
prompt = no

[req_dn]
CN = Test CI
OU = TESTCERT
O = RSPTEST
C = IT

[v3_ci]
subjectKeyIdentifier = hash
basicConstraints = critical,CA:TRUE
keyUsage = critical,keyCertSign,cRLSign
certificatePolicies = critical,2.23.146.1.2.1.0
EOF

# 生成自簽名 CI 憑證
openssl req -new -x509 -key "${WORK_DIR}/SK_CI.pem" \
    -out "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    -days 12775 \
    -config "${WORK_DIR}/ci_v3.cnf" \
    -extensions v3_ci

# 轉換為 DER 格式
openssl x509 -in "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" -outform DER \
    -out "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.der"

# 獲取 CI 的 Subject Key ID
CI_SKID=$(openssl x509 -in "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" -noout -text | grep -A1 "Subject Key Identifier" | tail -1 | tr -d ' :')
echo "   CI Subject Key ID: ${CI_SKID}"

# === 2. 生成 SM-DP+ DPauth 憑證 ===
echo ""
echo "2. 生成 SM-DP+ DPauth 憑證..."

openssl ecparam -name prime256v1 -genkey -noout -out "${WORK_DIR}/SK_DPauth.pem"

cat > "${WORK_DIR}/dpauth.cnf" << 'EOF'
[req]
distinguished_name = req_dn
prompt = no

[req_dn]
CN = testsmdpplus1.example.com
OU = SM-DP+
O = RSPTEST
C = IT
EOF

openssl req -new -key "${WORK_DIR}/SK_DPauth.pem" \
    -out "${WORK_DIR}/DPauth.csr" \
    -config "${WORK_DIR}/dpauth.cnf"

cat > "${WORK_DIR}/dpauth_ext.cnf" << 'EOF'
[v3_dpauth]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
certificatePolicies = 2.23.146.1.2.1.4
EOF

openssl x509 -req -in "${WORK_DIR}/DPauth.csr" \
    -CA "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    -CAkey "${WORK_DIR}/SK_CI.pem" \
    -CAcreateserial \
    -out "${CERT_DIR}/DPauth/CERT_S_SM_DPauth_ECDSA_NIST.pem" \
    -days 3650 \
    -extfile "${WORK_DIR}/dpauth_ext.cnf" \
    -extensions v3_dpauth

openssl x509 -in "${CERT_DIR}/DPauth/CERT_S_SM_DPauth_ECDSA_NIST.pem" -outform DER \
    -out "${CERT_DIR}/DPauth/CERT_S_SM_DPauth_ECDSA_NIST.der"

# 把 DPauth 私鑰複製到 DPauth 目錄供 SM-DP+ 使用
cp "${WORK_DIR}/SK_DPauth.pem" "${CERT_DIR}/DPauth/SK_S_SM_DPauth_ECDSA_NIST.pem"

# === 3. 生成 SM-DP+ DPpb 憑證 ===
echo ""
echo "3. 生成 SM-DP+ DPpb 憑證..."

openssl ecparam -name prime256v1 -genkey -noout -out "${WORK_DIR}/SK_DPpb.pem"

cat > "${WORK_DIR}/dppb.cnf" << 'EOF'
[req]
distinguished_name = req_dn
prompt = no

[req_dn]
CN = testsmdpplus1.example.com
OU = SM-DP+ PB
O = RSPTEST
C = IT
EOF

openssl req -new -key "${WORK_DIR}/SK_DPpb.pem" \
    -out "${WORK_DIR}/DPpb.csr" \
    -config "${WORK_DIR}/dppb.cnf"

cat > "${WORK_DIR}/dppb_ext.cnf" << 'EOF'
[v3_dppb]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature,keyAgreement
certificatePolicies = 2.23.146.1.2.1.5
EOF

openssl x509 -req -in "${WORK_DIR}/DPpb.csr" \
    -CA "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    -CAkey "${WORK_DIR}/SK_CI.pem" \
    -CAcreateserial \
    -out "${CERT_DIR}/DPpb/CERT_S_SM_DPpb_ECDSA_NIST.pem" \
    -days 3650 \
    -extfile "${WORK_DIR}/dppb_ext.cnf" \
    -extensions v3_dppb

openssl x509 -in "${CERT_DIR}/DPpb/CERT_S_SM_DPpb_ECDSA_NIST.pem" -outform DER \
    -out "${CERT_DIR}/DPpb/CERT_S_SM_DPpb_ECDSA_NIST.der"

# 把 DPpb 私鑰複製到 DPpb 目錄供 SM-DP+ 使用
cp "${WORK_DIR}/SK_DPpb.pem" "${CERT_DIR}/DPpb/SK_S_SM_DPpb_ECDSA_NIST.pem"

# === 4. 生成 EUM 憑證 (Variant O - 使用 nameConstraints) ===
echo ""
echo "4. 生成 EUM 憑證 (Variant O with nameConstraints)..."

# 提取 EID 的前 8 位 IIN (Issuer Identification Number)
EID_IIN="${TEST_EID:0:8}"
echo "   EID IIN (前 8 位): ${EID_IIN}"

openssl ecparam -name prime256v1 -genkey -noout -out "${WORK_DIR}/SK_EUM.pem"

cat > "${WORK_DIR}/eum.cnf" << 'EOF'
[req]
distinguished_name = req_dn
prompt = no

[req_dn]
CN = Test EUM
OU = TESTCERT
O = RSPTEST
C = IT
EOF

openssl req -new -key "${WORK_DIR}/SK_EUM.pem" \
    -out "${WORK_DIR}/EUM.csr" \
    -config "${WORK_DIR}/eum.cnf"

# Variant O EUM 憑證：
# - certificatePolicies = 2.23.146.1.2.1.2 (EUM Variant O)
# - nameConstraints 包含允許的 IIN (作為 DirectoryName 中的 serialNumber)
cat > "${WORK_DIR}/eum_ext.cnf" << EOF
[v3_eum]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:TRUE,pathlen:0
keyUsage = critical,keyCertSign,cRLSign
certificatePolicies = 2.23.146.1.2.1.2
nameConstraints = critical,permitted;dirName:permitted_eid

[permitted_eid]
serialNumber = ${EID_IIN}
EOF

openssl x509 -req -in "${WORK_DIR}/EUM.csr" \
    -CA "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    -CAkey "${WORK_DIR}/SK_CI.pem" \
    -CAcreateserial \
    -out "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.pem" \
    -days 7300 \
    -extfile "${WORK_DIR}/eum_ext.cnf" \
    -extensions v3_eum

openssl x509 -in "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.pem" -outform DER \
    -out "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.der"

echo "   EUM 憑證 nameConstraints 包含 IIN: ${EID_IIN}"

# === 5. 生成 eUICC 憑證 ===
echo ""
echo "5. 生成 eUICC 憑證..."

# 簽章私鑰
openssl ecparam -name prime256v1 -genkey -noout -out "${CERT_DIR}/eUICC/SK_EUICC_ECDSA_NIST.pem"

# ECKA 私鑰 (用於金鑰協商)
openssl ecparam -name prime256v1 -genkey -noout -out "${CERT_DIR}/eUICC/SK_EUICC_ECKA_NIST.pem"
openssl ec -in "${CERT_DIR}/eUICC/SK_EUICC_ECKA_NIST.pem" -pubout -out "${CERT_DIR}/eUICC/PK_EUICC_ECKA_NIST.pem" 2>/dev/null

cat > "${WORK_DIR}/euicc.cnf" << EOF
[req]
distinguished_name = req_dn
prompt = no

[req_dn]
serialNumber = ${TEST_EID}
CN = Test eUICC
OU = TESTCERT
O = RSPTEST
C = IT
EOF

openssl req -new -key "${CERT_DIR}/eUICC/SK_EUICC_ECDSA_NIST.pem" \
    -out "${WORK_DIR}/EUICC.csr" \
    -config "${WORK_DIR}/euicc.cnf"

cat > "${WORK_DIR}/euicc_ext.cnf" << 'EOF'
[v3_euicc]
subjectKeyIdentifier = hash
authorityKeyIdentifier = keyid:always
basicConstraints = critical,CA:FALSE
keyUsage = critical,digitalSignature
certificatePolicies = 2.23.146.1.2.1.1
EOF

openssl x509 -req -in "${WORK_DIR}/EUICC.csr" \
    -CA "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.pem" \
    -CAkey "${WORK_DIR}/SK_EUM.pem" \
    -CAcreateserial \
    -out "${CERT_DIR}/eUICC/CERT_EUICC_ECDSA_NIST.pem" \
    -days 3650 \
    -extfile "${WORK_DIR}/euicc_ext.cnf" \
    -extensions v3_euicc

openssl x509 -in "${CERT_DIR}/eUICC/CERT_EUICC_ECDSA_NIST.pem" -outform DER \
    -out "${CERT_DIR}/eUICC/CERT_EUICC_ECDSA_NIST.der"

# === 清理臨時文件 ===
echo ""
echo "6. 清理臨時文件..."
rm -f "${WORK_DIR}"/*.csr "${WORK_DIR}"/*.cnf "${WORK_DIR}"/*.srl

# === 驗證 ===
echo ""
echo "=== 驗證憑證鏈 ==="

echo "CI 憑證:"
openssl x509 -in "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" -noout -subject

echo ""
echo "DPauth 憑證鏈驗證:"
openssl verify -CAfile "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    "${CERT_DIR}/DPauth/CERT_S_SM_DPauth_ECDSA_NIST.pem" || true

echo ""
echo "DPpb 憑證鏈驗證:"
openssl verify -CAfile "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    "${CERT_DIR}/DPpb/CERT_S_SM_DPpb_ECDSA_NIST.pem" || true

echo ""
echo "EUM 憑證鏈驗證:"
openssl verify -CAfile "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" \
    "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.pem" || true

echo ""
echo "eUICC 憑證 Subject (含 EID):"
openssl x509 -in "${CERT_DIR}/eUICC/CERT_EUICC_ECDSA_NIST.pem" -noout -subject

echo ""
echo "EUM 憑證 nameConstraints:"
openssl x509 -in "${CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.pem" -noout -text | grep -A5 "Name Constraints"

echo ""
echo "=== CI Subject Key Identifier ==="
openssl x509 -in "${CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem" -noout -text | grep -A1 "Subject Key Identifier" | tail -1

echo ""
echo "=== 完成 ==="
echo "所有憑證已生成！"
echo ""
echo "憑證目錄內容:"
find "${CERT_DIR}" -name "*.pem" -o -name "*.der" | sort
