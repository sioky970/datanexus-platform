#!/bin/bash
TOKEN="c347f29459defd2257eea01f8c561550846c82d604a6da65"
BASE="http://127.0.0.1:8080"

echo "=== Calling generate ==="
curl -s -X POST "$BASE/api/industry/data/generate" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json"
echo ""

echo "=== Polling ==="
for i in $(seq 1 72); do
  sleep 5
  RESP=$(curl -s "$BASE/api/industry/data/latest" -H "Authorization: Bearer $TOKEN")
  STATUS=$(echo "$RESP" | grep -o '"generateStatus":"[^"]*"' | head -1 | cut -d'"' -f4)
  echo "[$((i*5))s] status=$STATUS"
  if [ "$STATUS" = "succeeded" ]; then
    echo "=== SUCCESS ==="
    echo "$RESP" | head -c 800
    exit 0
  fi
  if [ "$STATUS" = "failed" ]; then
    echo "=== FAILED ==="
    echo "$RESP" | head -c 500
    exit 1
  fi
done
echo "=== TIMEOUT ==="
exit 1
