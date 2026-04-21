import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  vus: 50,
  duration: "30s",
};

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";

export default function () {
  const res = http.get(`${BASE_URL}/api/test`);

  check(res, {
    "allowed (200)": (r) => r.status === 200,
    "rate limited (429)": (r) => r.status === 429,
  });

  sleep(0.1);
}
