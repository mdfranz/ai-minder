#!/usr/bin/env bash
set -euo pipefail

PROJECTS=(
  gemini-april-2025
  another-gemini-project-486521
  gen-lang-client-0593799513
)

for PROJECT in "${PROJECTS[@]}"; do
  echo "Enabling Data Access audit logs for $PROJECT..."
  POLICY_FILE="/tmp/policy-${PROJECT}.json"

  gcloud projects get-iam-policy "$PROJECT" --format=json > "$POLICY_FILE"

  python3 - "$POLICY_FILE" <<'PYEOF'
import json, sys

SERVICES = [
    "aiplatform.googleapis.com",
    # generativelanguage.googleapis.com does not support service-level audit log config
]

with open(sys.argv[1]) as f:
    policy = json.load(f)

existing = {a["service"] for a in policy.get("auditConfigs", [])}
for svc in SERVICES:
    if svc not in existing:
        policy.setdefault("auditConfigs", []).append({
            "service": svc,
            "auditLogConfigs": [{"logType": "DATA_READ"}],
        })

with open(sys.argv[1], "w") as f:
    json.dump(policy, f, indent=2)
PYEOF

  gcloud projects set-iam-policy "$PROJECT" "$POLICY_FILE" --quiet
  echo "Done: $PROJECT"
done

echo ""
echo "Audit logging enabled. New API calls will appear in Cloud Logging within a few minutes."
echo "Run: ./gcp-ai keys list --last-used"
