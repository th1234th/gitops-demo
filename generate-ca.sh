
mkdir -p /root/keys && cd /root/keys
SVC=webhook-server
NS=webhook-demo

# 1. Create the CA (self-signed)
openssl req -x509 -newkey rsa:2048 -nodes -days 365 \
  -keyout ca.key -out ca.crt -subj "/CN=webhook-demo-ca"

# 2. Create the server key and a certificate signing request (CSR)
openssl req -newkey rsa:2048 -nodes \
  -keyout webhook-server-tls.key -out webhook-server-tls.csr \
  -subj "/CN=${SVC}.${NS}.svc"

# 3. List the DNS names the certificate must be valid for (SAN)
cat > san.ext <<EOF
subjectAltName=DNS:${SVC},DNS:${SVC}.${NS},DNS:${SVC}.${NS}.svc,DNS:${SVC}.${NS}.svc.cluster.local
EOF

# 4. Sign the CSR with the CA
openssl x509 -req -in webhook-server-tls.csr \
  -CA ca.crt -CAkey ca.key -CAcreateserial \
  -out webhook-server-tls.crt -days 365 -extfile san.ext







##########################################################

cd /root/keys
SVC=webhook-svc NS=webhook-demo
openssl req -newkey rsa:2048 -nodes -keyout webhook-server-tls.key \
  -out webhook-server-tls.csr -subj "/CN=${SVC}.${NS}.svc"
echo "subjectAltName=DNS:${SVC},DNS:${SVC}.${NS},DNS:${SVC}.${NS}.svc,DNS:${SVC}.${NS}.svc.cluster.local" > san.ext
openssl x509 -req -in webhook-server-tls.csr -CA ca.crt -CAkey ca.key -CAcreateserial \
  -out webhook-server-tls.crt -days 365 -extfile san.ext

k -n webhook-demo create secret tls webhook-secret-tls \
  --cert=webhook-server-tls.crt --key=webhook-server-tls.key \
  --dry-run=client -o yaml | k apply -f -
k -n webhook-demo rollout restart deploy webhook-server



##########################################