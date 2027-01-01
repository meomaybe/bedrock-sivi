// Static-analysis derived offsets for libminecraftpe.so (Play Store arm64-v8a,
// stripped, PairIP protected).  All addresses are ELF virtual addresses
// (runtime = load_base + offset).
#pragma once

#include <cstddef>
#include <cstdint>
#include <map>
#include <string>
#include <vector>

namespace bds {

struct ReconSymbol {
    const char* name;
    uint64_t offset;
    const char* abi;
    const char* note;
};

// Built-in table recovered with REA / Capstone static analysis (see REPORT.md).
const std::vector<ReconSymbol>& builtin_recon_symbols();

struct OffsetsConfig {
    std::string source_file;
    std::string entry = "server_instance_initialize_server";
    std::string entry_mode = "sret_x8";   // sret_x8 | void_this_args | void_this
    uint64_t entry_override = 0;          // 0 = use resolved entry
    size_t this_size = 0x3a0;
    size_t args_size = 0x800;
    size_t ret_size = 0x400;
    bool call_ctor = false;
    std::map<std::string, uint64_t> custom;
};

// Loads optional JSON file written in the bds_offsets.json schema.
bool load_offsets_file(const std::string& path, OffsetsConfig& cfg, std::string& err);

bool resolve_symbol_offset(const OffsetsConfig& cfg, const std::string& name, uint64_t& out);

} // namespace bds
