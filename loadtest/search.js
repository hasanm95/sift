import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Rate } from 'k6/metrics'

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080';

const searchLatency = new Trend('search_latency', true);
const detailLatency = new Trend('detail_latency', true);
const emptyResults = new Rate('empty_results');

const TYPES = ['vehicles', 'electronics', 'furniture', 'clothing', 
'sports', 'books', 'home-garden', 'other'];
const LOCATIONS = ['Berlin', 'Hamburg', 'Munich', 'Cologne', 'Frankfurt', 
'Stuttgart'];
const SELECTIVE = ['laptop', 'phone', 'chair', 'sofa', 'bike', 'car', 
'jacket', 'shoes', 'table', 'desk', 'camera', 'monitor'];
const COMMON = ['new', 'used', 'vintage', 'modern', 'large', 'compact'];
const FUZZY = ['lapto', 'labtop', 'chai', 'sofa', 'bik'];

export const options = {
    scenarios: {
        buyers: {
            executor: 'ramping-vus',
            startVUs: 0,
            gracefulStop: '30s',
            stages: [
                { duration: '1m', target: 50 },
                { duration: '2m', target: 200 },
                { duration: '3m', target: 500 },
                { duration: '3m', target: 1000 },
                { duration: '30s', target: 0 },
            ],
        }
    },
    thresholds: {
        http_req_failed: ['rate<0.01'],
       'search_latency{shape:selective}': ['p(95)<150'],
        'search_latency{shape:filtered}': ['p(95)<150'],
        'search_latency{shape:page2}': ['p(95)<150'],
        'search_latency{shape:fuzzy}': ['p(95)<150'],
        'search_latency{shape:default}': ['p(95)<50'],
        'search_latency{shape:filters_only}': ['p(95)<50'],
        'search_latency{shape:common}': ['p(95)<150'],
        'detail_latency': ['p(95)<100'],
    }
}

function pick(list) {
    return list[Math.floor(Math.random() * list.length)];
}

function search(query, shape) {
    const res = http.get(`${BASE_URL}/search?${query}`, {
        tags: { shape },
        timeout: '65s',
    });

    searchLatency.add(res.timings.duration, { shape });

    const ok = check(res, {
        'search status 200': (r) => r.status === 200,
        'search has data field': (r) => r.status === 200 && r.json('data') !== 
    undefined,
    });

    if (res.status === 200) {
        const items = res.json('data') || [];
        emptyResults.add(items.length === 0, { shape });
        return { 
            ok, 
            res, 
            items 
        };
    }

    return { ok, res, items: [] };
}

export function setup() {
    http.get(`${BASE_URL}/health`);
    for (const q of ['laptop', 'chair', 'new']) {
        http.get(`${BASE_URL}/search?q=${encodeURIComponent(q)}&limit=20`);
    }
}

export default function () {
    const roll = Math.random();
    let out;

    if (roll < 0.25) {
        out = search(`q=${encodeURIComponent(pick(SELECTIVE))}&limit=20`, 
    'selective');
    } else if (roll < 0.50) {
        const q = encodeURIComponent(pick(SELECTIVE));
        const type = encodeURIComponent(pick(TYPES));
        const min = Math.floor(Math.random() * 100000);
        out = search(`q=${q}&type=${type}&min_price=${min}&max_price=${min + 200000}&limit=20`, 'filtered');
    } else if (roll < 0.70) {
        out = search(`q=${encodeURIComponent(pick(COMMON))}&limit=20`, 'common');
        } else if (roll < 0.80) {
            out = search(`q=${encodeURIComponent(pick(FUZZY))}&limit=20`, 'fuzzy');
        } else if (roll < 0.90) {
            const type = encodeURIComponent(pick(TYPES));
            const loc = encodeURIComponent(pick(LOCATIONS));
            out = search(`type=${type}&location=${loc}&max_price=100000&limit=20`, 'filters_only');
    } else {
        out = search('limit=20', 'default');
    }

    if (out.res.status === 200 && out.res.json('has_more') && Math.random() < 0.2) {
        const cursor = encodeURIComponent(out.res.json('next_cursor'));
        const base = out.res.request.url.split('?')[1];
        search(`${base}&cursor=${cursor}`, 'page2');
    }

    if (out.items.length > 0 && Math.random() < 0.5) {
        const id = out.items[Math.floor(Math.random() * out.items.length)].id;
        const res = http.get(`${BASE_URL}/listings/${id}`, { tags: { shape: 'detail' }, timeout: '65s' });
        detailLatency.add(res.timings.duration);
        check(res, { 'detail not 5xx': (r) => r.status < 500 });
    }

    sleep(Math.random() * 2 + 0.5);
}