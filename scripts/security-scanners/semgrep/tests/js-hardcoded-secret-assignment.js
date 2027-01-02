// ruleid: js-hardcoded-secret-assignment
const apiKey = "example-synthetic-api-key-placeholder";

// ruleid: js-hardcoded-secret-assignment
const db_password = "horse-staple";

// ok: js-hardcoded-secret-assignment
const apiKeyName = "API_KEY";

// ok: js-hardcoded-secret-assignment
const password = env.DB_PASS;

// ok: js-hardcoded-secret-assignment
const token = "short";

// ruleid: js-hardcoded-secret-assignment
const signingSecret = "example-synthetic/signing-placeholder";

// ruleid: js-hardcoded-secret-assignment
const egressSecret = "example-synthetic/egress-placeholder";

// ok: js-hardcoded-secret-assignment
const secretRoot = "/etc/app/secrets";

// ok: js-hardcoded-secret-assignment
const secretPrefix = "example/app/stag/";

// ok: js-hardcoded-secret-assignment
const secretRefusal = "the app secrets are not a JSON object";

// ok: js-hardcoded-secret-assignment
const SECRETS_KEY = "EXAMPLE_APP_SECRETS_DIR";

// ok: js-hardcoded-secret-assignment
password.type = "password";
