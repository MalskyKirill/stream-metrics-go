import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://host.docker.internal:8080';
const RATE = Number(__ENV.RATE || 500);
const DURATION = __ENV.DURATION || '5m';

export const options = {
    scenarios: {
        load_test: {
            executor: 'constant-arrival-rate',
            rate: RATE,
            timeUnit: '1s',
            duration: DURATION,
            preAllocatedVUs: 300,
            maxVUs: 300,
        },
    },

    thresholds: {
        http_req_duration: ['p(95)<50'],
        http_req_failed: ['rate<0.01'],
        checks: ['rate>=0.99'],
        dropped_iterations: ['count==0'],
    },
};

export default function () {
    const normal = Math.random() < 0.5;

    const payload = JSON.stringify({
        timestamp: new Date().toISOString(),
        cpu: normal ? 40 : 60,
        rps: normal ? 400 : 600,
    });

    const response = http.post(
        `${BASE_URL}/analyze`,
        payload,
        {
            headers: {
                'Content-Type': 'application/json',
            },
            timeout: '5s',
            redirects: 0,
        }
    );

    check(response, {
        'status is 202': (r) => r.status === 202,
    });
}