local key         = KEYS[1]
local capacity    = tonumber(ARGV[1])
local rate        = tonumber(ARGV[2]) -- tokens per second
local now         = tonumber(ARGV[3]) -- current time in ms
local ttl         = tonumber(ARGV[4]) -- TTL in ms

local data        = redis.call("HMGET", key, "tokens", "last_refill")
local tokens      = tonumber(data[1])
local last_refill = tonumber(data[2])

if tokens == nil then
    tokens      = capacity
    last_refill = now
end

local elapsed = (now - last_refill) / 1000.0
tokens = math.min(capacity, tokens + elapsed * rate)

local allowed = 0
if tokens >= 1 then
    tokens  = tokens - 1
    allowed = 1
end

redis.call("HSET", key, "tokens", tokens, "last_refill", now)
redis.call("PEXPIRE", key, ttl)

-- retry_after_ms: milliseconds until the bucket has at least 1 token.
-- Zero when the request was allowed.
local retry_after_ms = 0
if allowed == 0 then
    retry_after_ms = math.ceil((1 - tokens) / rate * 1000)
end

return {allowed, math.floor(tokens), retry_after_ms}
