import http from 'k6/http';
import { check } from 'k6';
import { Counter, Rate } from 'k6/metrics';

const GATEWAY = __ENV.GATEWAY_URL || 'http://localhost:8080';
const KEYCLOAK = __ENV.KEYCLOAK_URL || 'http://localhost:8080';
const RATE = Number(__ENV.RATE || 5);
const DURATION = __ENV.DURATION || '2m';
const PRICE = 100; // мелкая сумма: антифрод не отклоняет

const ALICE_ID = '01900000-0000-7000-8000-000000000101';
const BOB_ID = '01900000-0000-7000-8000-000000000102';

const purchases = new Counter('shop_purchases_total');
const failures = new Rate('shop_failures');

export const options = {
    scenarios: {
        shop: {
            executor: 'constant-arrival-rate',
            rate: RATE,
            timeUnit: '1s',
            duration: DURATION,
            preAllocatedVUs: RATE * 4,
            maxVUs: RATE * 10,
        },
    },
    thresholds: {
        shop_failures: ['rate<0.01'],
        http_req_failed: ['rate<0.01'],
    },
};

// UUIDv7: request_id валидируется как UUIDv7, v4 не пройдёт.
function uuidv7() {
    let ts = Date.now();
    const b = new Uint8Array(16);
    for (let i = 5; i >= 0; i--) {
        b[i] = ts % 256;
        ts = Math.floor(ts / 256);
    }
    for (let i = 6; i < 16; i++) b[i] = Math.floor(Math.random() * 256);
    b[6] = (b[6] & 0x0f) | 0x70;
    b[8] = (b[8] & 0x3f) | 0x80;
    const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
    return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`;
}

function durationSeconds(d) {
    const m = /^(\d+)(s|m)$/.exec(d);
    if (!m) throw new Error(`DURATION: ожидал 90s или 2m, получил ${d}`);
    return Number(m[1]) * (m[2] === 'm' ? 60 : 1);
}

function token(username) {
    const res = http.post(`${KEYCLOAK}/realms/ecommerce/protocol/openid-connect/token`, {
        client_id: 'course-tests',
        grant_type: 'password',
        scope: 'openid',
        username: username,
        password: 'course-password',
    });
    if (res.status !== 200) throw new Error(`token ${username}: ${res.status} ${res.body}`);
    return res.json('access_token');
}

function auth(tok) {
    return { headers: { Authorization: `Bearer ${tok}`, 'Content-Type': 'application/json' } };
}

export function setup() {
    // Токены Keycloak живут 300s: длинный прогон дал бы стену 401 вместо нагрузки.
    if (durationSeconds(DURATION) > 240) {
        throw new Error('DURATION > 240s: разбей прогон на части, иначе токены истекут');
    }

    const mgr = token('carol');
    const sku = `LOAD-${uuidv7().toUpperCase()}`;
    const created = http.post(
        `${GATEWAY}/v1/products`,
        JSON.stringify({ sku: sku, name: 'Load hoodie', price: PRICE }),
        auth(mgr),
    );
    if (created.status !== 201 && created.status !== 409) {
        throw new Error(`product: ${created.status} ${created.body}`);
    }
    const stocked = http.put(`${GATEWAY}/v1/products/${sku}/stock`, JSON.stringify({ count: 1000000 }), auth(mgr));
    if (stocked.status !== 204) throw new Error(`stock: ${stocked.status} ${stocked.body}`);

    const buyers = [
        { id: ALICE_ID, tok: token('alice'), chat: '42001' },
        { id: BOB_ID, tok: token('bob'), chat: '42002' },
    ];
    for (const b of buyers) {
        const bind = http.put(`${GATEWAY}/v1/users/${b.id}/telegram`, JSON.stringify({ chat_id: b.chat }), auth(b.tok));
        if (bind.status !== 204) throw new Error(`bind ${b.id}: ${bind.status} ${bind.body}`);
    }
    return { sku: sku, buyers: buyers };
}

export default function (data) {
    const buyer = data.buyers[__VU % data.buyers.length];
    const h = auth(buyer.tok);
    let ok = true;

    const add = http.post(
        `${GATEWAY}/v1/users/${buyer.id}/cart/items`,
        JSON.stringify({ sku: data.sku, count: 1 }),
        h,
    );
    ok = check(add, { 'add 204': (r) => r.status === 204 }) && ok;

    const co = http.post(
        `${GATEWAY}/v1/users/${buyer.id}/checkouts`,
        JSON.stringify({ request_id: uuidv7() }),
        h,
    );
    ok = check(co, { 'checkout 201': (r) => r.status === 201 }) && ok;
    if (co.status !== 201) {
        failures.add(1);
        return;
    }

    const orderID = co.json('order_id');
    const pay = __ITER % 2 === 0;
    const res = pay
        ? http.post(`${GATEWAY}/v1/orders/${orderID}/payments`, null, h)
        : http.post(`${GATEWAY}/v1/orders/${orderID}/cancellations`, null, h);
    ok = check(res, { 'pay/cancel 204': (r) => r.status === 204 }) && ok;

    failures.add(ok ? 0 : 1);
    if (ok) purchases.add(1);
}