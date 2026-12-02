# NIST FIPS 180-2 / CSRC example vectors: "abc", the empty message, the 448-bit message.
{ printf 'abc' | sha256sum; printf '' | sha256sum
  printf 'abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq' | sha256sum; } > "$1"
