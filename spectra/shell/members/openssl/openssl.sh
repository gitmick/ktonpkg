# a server certificate signed by a member CA verifies, with the SAN asked for; against another CA it does not
# (X509_V_ERR_UNABLE_TO_GET_ISSUER_CERT_LOCALLY = 20); SHA-256 of "abc" (NIST)
q() { "$@" > /dev/null 2>&1; }
q openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.pem -subj /CN=member-ca -days 30
q openssl req -x509 -newkey rsa:2048 -nodes -keyout other.key -out other.pem -subj /CN=other-ca -days 30
q openssl req -newkey rsa:2048 -nodes -keyout srv.key -out srv.csr -subj /CN=iq.example.test
printf 'subjectAltName=DNS:iq.example.test\n' > ext
q openssl x509 -req -in srv.csr -CA ca.pem -CAkey ca.key -CAcreateserial -out srv.pem -days 30 -extfile ext
{ openssl verify -CAfile ca.pem srv.pem 2> /dev/null; echo "rc=$?"
  openssl x509 -in srv.pem -noout -ext subjectAltName
  printf abc | openssl dgst -sha256
  openssl verify -CAfile other.pem srv.pem 2>&1 | grep -o 'error 20 at 0 depth lookup: unable to get local issuer certificate'
  openssl verify -CAfile other.pem srv.pem > /dev/null 2>&1; echo "rc=$?"; } > "$1"
