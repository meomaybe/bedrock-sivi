// Bedrock server.properties parser used by the headless AppPlatform emulation.
#pragma once

#include <map>
#include <string>
#include <vector>

namespace bds {

class ServerProperties {
public:
    // Loads `path`; if it does not exist, writes a default file first.
    static ServerProperties load_or_create(const std::string& path);

    bool contains(const std::string& key) const;
    std::string get(const std::string& key, const std::string& def = "") const;
    int get_int(const std::string& key, int def = 0) const;
    bool get_bool(const std::string& key, bool def = false) const;

    void set(const std::string& key, const std::string& value);
    const std::map<std::string, std::string>& all() const { return values_; }
    std::string dump() const;

    // Returns the list of default keys in canonical order.
    static const std::vector<std::pair<std::string, std::string>>& defaults();

private:
    std::map<std::string, std::string> values_;
};

std::string trim_copy(const std::string& s);
} // namespace bds
