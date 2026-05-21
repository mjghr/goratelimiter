local key        = KEYS[1]
local limit      = tonumber(ARGV[1])
local window_ms  = tonumber(ARGV[2]) -- window size in ms
local now        = tonumber(ARGV[3]) -- current time in ms

-- Derive a window-scoped key so each window has its own counter.
local window_start = math.floor(now / window_ms) * window_ms
local window_key   = key .. ":" .. window_start

local count = redis.call("INCR", window_key)

-- Set expiry on first write so Redis cleans up old windows automatically.
if count == 1 then
    redis.call("PEXPIRE", window_key, window_ms)
end

local allowed = 0
if count <= limit then
    allowed = 1
end

local remaining = math.max(0, limit - count)

-- Time until the current window ends (i.e. the next window starts).
local retry_after_ms = 0
if allowed == 0 then
    retry_after_ms = window_start + window_ms - now
end

return {allowed, remaining, retry_after_ms}
