local tx = cjson.decode(ARGV[1])

-- Check the snapshots again at commit time, before changing anything.
for key, expected in pairs(tx.checks) do
    if redis.call("GET", key) ~= expected then
        return 0
    end
end

for key, members in pairs(tx.sets) do
    if redis.call("SCARD", key) ~= #members then
        return 0
    end
    for _, member in ipairs(members) do
        if redis.call("SISMEMBER", key, member) ~= 1 then
            return 0
        end
    end
end

local commands = {}
for key, write in pairs(tx.writes) do
    if write.keep_ttl then
        table.insert(commands, {"SET", key, write.data, "KEEPTTL"})
    else
        table.insert(commands, {"SET", key, write.data, "PX", tostring(write.ttl)})
    end
end

-- Delete after updating flags, so a revoked token cannot be recreated.
for _, key in ipairs(tx.deletes) do
    table.insert(commands, {"DEL", key})
end

for _, index in ipairs(tx.indexes) do
    local keyType = redis.call("TYPE", index.key).ok
    if keyType ~= "none" and keyType ~= "set" then
        return redis.error_reply("invalid token index type")
    end
    table.insert(commands, {"SADD", index.key, index.signature})
    table.insert(commands, {"PEXPIRE", index.key, tostring(index.ttl)})
end

-- Redis scripts cannot roll back runtime errors. Validate command permissions
-- before any write, just as key types and snapshots were checked above.
for _, command in ipairs(commands) do
    if not redis.acl_check_cmd(unpack(command)) then
        return redis.error_reply("token transaction command not permitted")
    end
end

for _, command in ipairs(commands) do
    redis.call(unpack(command))
end

return 1
