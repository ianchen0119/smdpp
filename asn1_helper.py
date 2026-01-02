#!/usr/bin/env python3
"""
ASN.1 Helper Service for SM-DP+ Client
Handles complex ASN.1 encoding for ES9+ protocol
"""
import sys
sys.path.insert(0, '/app/pysim')

import json
import base64
from http.server import HTTPServer, BaseHTTPRequestHandler
from pySim.esim import rsp
from cryptography import x509
from cryptography.x509.oid import ExtensionOID

# Load certificates once at startup
CERT_DIR = '/app/pysim/smdpp-data/certs'

def get_ci_skid():
    """Extract Subject Key Identifier from CI certificate"""
    with open(f'{CERT_DIR}/CertificateIssuer/CERT_CI_ECDSA_NIST.pem', 'rb') as f:
        ci_cert = x509.load_pem_x509_certificate(f.read())
    
    try:
        skid_ext = ci_cert.extensions.get_extension_for_oid(ExtensionOID.SUBJECT_KEY_IDENTIFIER)
        return skid_ext.value.digest
    except Exception as e:
        print(f"Warning: Could not extract CI SKID: {e}")
        return bytes.fromhex('b615047709d1089e6062c1c92e6ba06efb2cfb29')

def load_certs():
    """Load and decode certificates"""
    with open(f'{CERT_DIR}/eUICC/CERT_EUICC_ECDSA_NIST.der', 'rb') as f:
        euicc_cert_der = f.read()
    with open(f'{CERT_DIR}/eUICC/CERT_EUM_ECDSA_NIST.der', 'rb') as f:
        eum_cert_der = f.read()
    
    euicc_cert_dict = rsp.asn1.decode('Certificate', euicc_cert_der)
    eum_cert_dict = rsp.asn1.decode('Certificate', eum_cert_der)
    
    return euicc_cert_dict, eum_cert_dict, euicc_cert_der, eum_cert_der

CI_PKID = get_ci_skid()
print(f"Loaded CI PKID: {CI_PKID.hex()}")

EUICC_CERT_DICT, EUM_CERT_DICT, EUICC_CERT_DER, EUM_CERT_DER = load_certs()


class ASN1Handler(BaseHTTPRequestHandler):
    def do_POST(self):
        content_length = int(self.headers.get('Content-Length', 0))
        body = self.rfile.read(content_length)
        data = json.loads(body)
        
        try:
            if self.path == '/encode/euiccInfo1':
                result = self.encode_euicc_info1(data)
            elif self.path == '/encode/euiccSigned1':
                result = self.encode_euicc_signed1(data)
            elif self.path == '/encode/authenticateServerResponse':
                result = self.encode_authenticate_server_response(data)
            elif self.path == '/encode/euiccSigned2':
                result = self.encode_euicc_signed2(data)
            elif self.path == '/encode/prepareDownloadResponse':
                result = self.encode_prepare_download_response(data)
            elif self.path == '/encode/profileInstallationResult':
                result = self.encode_profile_installation_result(data)
            else:
                self.send_error(404, 'Unknown endpoint')
                return
            
            self.send_response(200)
            self.send_header('Content-Type', 'application/json')
            self.end_headers()
            self.wfile.write(json.dumps(result).encode())
        except Exception as e:
            self.send_error(500, str(e))
    
    def encode_euicc_info1(self, data):
        """Encode EUICCInfo1"""
        info1 = {
            'svn': bytes.fromhex('020200'),
            'euiccCiPKIdListForVerification': [CI_PKID],
            'euiccCiPKIdListForSigning': [CI_PKID],
        }
        encoded = rsp.asn1.encode('EUICCInfo1', info1)
        return {'encoded': base64.b64encode(encoded).decode()}
    
    def encode_euicc_signed1(self, data):
        """Encode EuiccSigned1"""
        euiccSigned1 = {
            'transactionId': bytes.fromhex(data['transactionId']),
            'serverAddress': data['serverAddress'],
            'serverChallenge': bytes.fromhex(data['serverChallenge']),
            'euiccInfo2': {
                'profileVersion': bytes.fromhex('020200'),
                'svn': bytes.fromhex('020200'),
                'euiccFirmwareVer': bytes.fromhex('010000'),
                'extCardResource': bytes.fromhex(''),
                'uiccCapability': (bytes.fromhex('027f00'), 21),
                'globalplatformVersion': bytes.fromhex('02020000'),
                'rspCapability': (bytes.fromhex('0f'), 4),
                'euiccCiPKIdListForVerification': [CI_PKID],
                'euiccCiPKIdListForSigning': [CI_PKID],
                'euiccCategory': 2,
                'forbiddenProfilePolicyRules': (bytes.fromhex('00'), 0),
                'ppVersion': bytes.fromhex('020200'),
                'sasAcreditationNumber': 'TEST-SAS-001',
            },
            'ctxParams1': ('ctxParamsForCommonAuthentication', {
                'matchingId': data.get('matchingId', ''),
                'deviceInfo': {
                    'tac': bytes.fromhex('3530323030303030'),
                    'deviceCapabilities': {},
                }
            })
        }
        encoded = rsp.asn1.encode('EuiccSigned1', euiccSigned1)
        return {'encoded': base64.b64encode(encoded).decode()}
    
    def encode_authenticate_server_response(self, data):
        """Encode AuthenticateServerResponse"""
        auth_resp_ok = {
            'euiccSigned1': rsp.asn1.decode('EuiccSigned1', bytes.fromhex(data['euiccSigned1'])),
            'euiccSignature1': bytes.fromhex(data['euiccSignature1']),
            'euiccCertificate': EUICC_CERT_DICT,
            'eumCertificate': EUM_CERT_DICT,
        }
        encoded = rsp.asn1.encode('AuthenticateServerResponse', ('authenticateResponseOk', auth_resp_ok))
        return {'encoded': base64.b64encode(encoded).decode()}
    
    def encode_euicc_signed2(self, data):
        """Encode EUICCSigned2"""
        euiccSigned2 = {
            'transactionId': bytes.fromhex(data['transactionId']),
            'euiccOtpk': bytes.fromhex(data['euiccOtpk']),
            'hashCc': bytes.fromhex(data.get('hashCc', '00' * 32)) if data.get('hashCc') else None,
        }
        # Remove None values
        euiccSigned2 = {k: v for k, v in euiccSigned2.items() if v is not None}
        
        encoded = rsp.asn1.encode('EUICCSigned2', euiccSigned2)
        return {'encoded': base64.b64encode(encoded).decode()}
    
    def encode_prepare_download_response(self, data):
        """Encode PrepareDownloadResponse"""
        resp_ok = {
            'euiccSigned2': rsp.asn1.decode('EUICCSigned2', bytes.fromhex(data['euiccSigned2'])),
            'euiccSignature2': bytes.fromhex(data['euiccSignature2']),
        }
        encoded = rsp.asn1.encode('PrepareDownloadResponse', ('downloadResponseOk', resp_ok))
        return {'encoded': base64.b64encode(encoded).decode()}
    
    def encode_profile_installation_result(self, data):
        """Encode ProfileInstallationResult notification"""
        # Build ProfileInstallationResultData
        pird = {
            'transactionId': bytes.fromhex(data['transactionId']),
            'notificationMetadata': {
                'seqNumber': 1,
                'profileManagementOperation': (bytes.fromhex('80'), 1),  # install bit
                'notificationAddress': data['notificationAddress'],
            },
            'smdpOid': '1.3.6.1.5.5.7.21.2',  # id-rsp-notify-success (as string)
            'finalResult': ('successResult', {
                'aid': bytes.fromhex('A0000005591010FFFFFFFF8900001100'),
                'simaResponse': bytes.fromhex(''),
            }) if data.get('success', True) else ('errorResult', {
                'bppCommandId': 1,
                'errorReason': 1,
            }),
        }
        
        pird_encoded = rsp.asn1.encode('ProfileInstallationResultData', pird)
        
        # The caller will sign this and create the full result
        return {
            'pirdEncoded': base64.b64encode(pird_encoded).decode(),
        }
    
    def log_message(self, format, *args):
        pass  # Silence logging


def main():
    port = 9999
    server = HTTPServer(('0.0.0.0', port), ASN1Handler)
    print(f'ASN1 Helper Service running on port {port}')
    server.serve_forever()


if __name__ == '__main__':
    main()
