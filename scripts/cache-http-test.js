import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL ||
    'http://host.docker.internal:8081';

const MODE = __ENV.MODE || 'with';

export const options = {
    scenarios: {
        cache_test: {
            executor: 'constant-arrival-rate',
            rate: Number(__ENV.RATE || 500),
            timeUnit: '1s',
            duration: __ENV.DURATION || '60s',
            preAllocatedVUs: 300,
            maxVUs: 300,
        },
    },

    summaryTrendStats: [
        'avg',
        'med',
        'p(90)',
        'p(95)',
        'p(99)',
        'max',
    ],

    thresholds: {
        http_req_failed: ['rate<0.01'],
        checks: ['rate>=0.99'],
        dropped_iterations: ['count==0'],
    },
};

export default function () {
    const response = http.get(
        `${BASE_URL}/latest`,
        {
            headers: {
                'X-Cache-Mode': MODE,
            },
        }
    );

    check(response, {
        'status is 200': (r) => r.status === 200,
    });
}