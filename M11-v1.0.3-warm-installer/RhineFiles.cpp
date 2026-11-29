#include "RhinePlugin.h"
#include <wincred.h>
#include <array>
#include <cwchar>
#include <vector>

namespace {

constexpr const wchar_t* valueNames[] = {
    L"DisplayName", L"DisplayVersion", L"InstallLocation", L"DisplayIcon",
    L"UninstallString", L"QuietUninstallString", L"NoModify", L"NoRepair"
};

struct Value {
    bool existed = false;
    DWORD type = 0;
    std::vector<BYTE> bytes;
};

struct FileChange {
    std::wstring destination, backup;
    bool published = false;
};

class Transaction {
    std::wstring registryKey;
    bool keyExisted = false;
    std::array<Value, std::size(valueNames)> values;
    std::vector<FileChange> changes;
    std::vector<std::wstring> createdDirs;

    static std::wstring parentDir(const std::wstring& path) {
        size_t split = path.find_last_of(L'\\');
        if (split == std::wstring::npos) return {};
        return path.substr(0, split == 2 && path[1] == L':' ? 3 : split);
    }

    bool ensureDirectory(const std::wstring& path) {
        if (path.empty()) return false;
        DWORD attr = GetFileAttributesW(path.c_str());
        if (attr != INVALID_FILE_ATTRIBUTES) return (attr & FILE_ATTRIBUTE_DIRECTORY) != 0;
        const auto parent = parentDir(path);
        if (parent == path || !ensureDirectory(parent)) return false;
        if (CreateDirectoryW(path.c_str(), nullptr)) {
            createdDirs.push_back(path);
            return true;
        }
        attr = GetFileAttributesW(path.c_str());
        return attr != INVALID_FILE_ATTRIBUTES && (attr & FILE_ATTRIBUTE_DIRECTORY);
    }

    static std::wstring tempFile(const std::wstring& dir) {
        wchar_t name[MAX_PATH];
        return GetTempFileNameW(dir.c_str(), L"rhm", 0, name) ? name : L"";
    }

    bool restoreRegistry() {
        if (!keyExisted) {
            LSTATUS status = RegDeleteKeyW(HKEY_CURRENT_USER, registryKey.c_str());
            return status == ERROR_SUCCESS || status == ERROR_FILE_NOT_FOUND;
        }
        HKEY key;
        if (RegOpenKeyExW(HKEY_CURRENT_USER, registryKey.c_str(), 0, KEY_SET_VALUE, &key) != ERROR_SUCCESS)
            return false;
        bool success = true;
        for (size_t i = 0; i < values.size(); ++i) {
            auto& value = values[i];
            LSTATUS status = value.existed ?
                RegSetValueExW(key, valueNames[i], 0, value.type, value.bytes.data(), DWORD(value.bytes.size())) :
                RegDeleteValueW(key, valueNames[i]);
            success &= status == ERROR_SUCCESS || (!value.existed && status == ERROR_FILE_NOT_FOUND);
        }
        RegCloseKey(key);
        return success;
    }

public:
    bool snapshot(std::wstring keyName) {
        registryKey = std::move(keyName);
        HKEY key;
        LSTATUS status = RegOpenKeyExW(HKEY_CURRENT_USER, registryKey.c_str(), 0, KEY_QUERY_VALUE, &key);
        if (status == ERROR_FILE_NOT_FOUND) return true;
        if (status != ERROR_SUCCESS) return false;
        keyExisted = true;
        bool success = true;
        for (size_t i = 0; i < values.size(); ++i) {
            auto& value = values[i];
            DWORD length = 0;
            status = RegQueryValueExW(key, valueNames[i], nullptr, &value.type, nullptr, &length);
            if (status == ERROR_FILE_NOT_FOUND) continue;
            if (status != ERROR_SUCCESS) {
                success = false;
                break;
            }
            value.bytes.resize(length);
            status = RegQueryValueExW(key, valueNames[i], nullptr, &value.type, value.bytes.data(), &length);
            if (status != ERROR_SUCCESS) {
                success = false;
                break;
            }
            value.existed = true;
        }
        RegCloseKey(key);
        return success;
    }

    bool publish(const std::wstring& source, const std::wstring& destination) {
        const auto dir = parentDir(destination);
        const DWORD attrs = GetFileAttributesW(destination.c_str());
        if (attrs != INVALID_FILE_ATTRIBUTES && (attrs & (FILE_ATTRIBUTE_DIRECTORY | FILE_ATTRIBUTE_REPARSE_POINT)))
            return false;
        if (source.empty() && attrs == INVALID_FILE_ATTRIBUTES) {
            DWORD error = GetLastError();
            return error == ERROR_FILE_NOT_FOUND || error == ERROR_PATH_NOT_FOUND;
        }
        if (!ensureDirectory(dir)) return false;
        std::wstring pending;
        if (!source.empty()) {
            pending = tempFile(dir);
            if (pending.empty()) return false;
            if (!CopyFileW(source.c_str(), pending.c_str(), FALSE)) {
                DeleteFileW(pending.c_str());
                return false;
            }
        }
        changes.push_back({destination, {}, false});
        auto& change = changes.back();
        if (attrs != INVALID_FILE_ATTRIBUTES) {
            auto backup = tempFile(dir);
            if (backup.empty() || !MoveFileExW(destination.c_str(), backup.c_str(), MOVEFILE_REPLACE_EXISTING)) {
                if (!backup.empty()) DeleteFileW(backup.c_str());
                if (!pending.empty()) DeleteFileW(pending.c_str());
                return false;
            }
            change.backup = std::move(backup);
        }
        if (!pending.empty()) {
            if (!MoveFileExW(pending.c_str(), destination.c_str(), 0)) {
                DeleteFileW(pending.c_str());
                return false;
            }
            change.published = true;
        }
        return true;
    }

    bool finish(bool commit, bool registryChanged) {
        bool success = true;
        if (!commit && registryChanged) success = restoreRegistry();
        for (auto change = changes.rbegin(); change != changes.rend(); ++change) {
            if (commit) {
                if (!change->backup.empty()) {
                    SetFileAttributesW(change->backup.c_str(), FILE_ATTRIBUTE_NORMAL);
                    success &= DeleteFileW(change->backup.c_str()) != FALSE;
                }
                continue;
            }
            if (change->published) {
                SetFileAttributesW(change->destination.c_str(), FILE_ATTRIBUTE_NORMAL);
                success &= DeleteFileW(change->destination.c_str()) != FALSE;
            }
            if (!change->backup.empty())
                success &= MoveFileExW(change->backup.c_str(), change->destination.c_str(), MOVEFILE_REPLACE_EXISTING) != FALSE;
        }
        if (!commit) {
            for (auto dir = createdDirs.rbegin(); dir != createdDirs.rend(); ++dir)
                success &= RemoveDirectoryW(dir->c_str()) != FALSE;
        }
        return success;
    }
};

Transaction* transaction = nullptr;
HANDLE setupMutex = nullptr;

bool removeOwnedTree(const std::wstring& path) {
    DWORD attrs = GetFileAttributesW(path.c_str());
    if (attrs == INVALID_FILE_ATTRIBUTES) {
        DWORD error = GetLastError();
        return error == ERROR_FILE_NOT_FOUND || error == ERROR_PATH_NOT_FOUND;
    }
    if (!(attrs & FILE_ATTRIBUTE_DIRECTORY)) {
        if (!(attrs & FILE_ATTRIBUTE_REPARSE_POINT) && (attrs & FILE_ATTRIBUTE_READONLY))
            SetFileAttributesW(path.c_str(), attrs & ~FILE_ATTRIBUTE_READONLY);
        return DeleteFileW(path.c_str()) != FALSE;
    }
    // Junctions and symbolic links are removed as links, never enumerated.
    if (attrs & FILE_ATTRIBUTE_REPARSE_POINT) return RemoveDirectoryW(path.c_str()) != FALSE;
    WIN32_FIND_DATAW item{};
    HANDLE search = FindFirstFileW((path + L"\\*").c_str(), &item);
    if (search != INVALID_HANDLE_VALUE) {
        bool success = true;
        do {
            if (std::wcscmp(item.cFileName, L".") && std::wcscmp(item.cFileName, L".."))
                success &= removeOwnedTree(path + L"\\" + item.cFileName);
        } while (FindNextFileW(search, &item));
        success &= GetLastError() == ERROR_NO_MORE_FILES;
        FindClose(search);
        if (!success) return false;
    } else if (GetLastError() != ERROR_FILE_NOT_FOUND) {
        return false;
    }
    return RemoveDirectoryW(path.c_str()) != FALSE;
}

bool validRoot(const std::wstring& root) {
    if (root.size() < 3) return false;
    if (root[1] == L':' && root[2] == L'\\') return true;
    return root.size() > 4 && root.starts_with(L"\\\\") && root[2] != L'?' && root[2] != L'.';
}

} // namespace

NSIS_EXPORT(Acquire) {
    Stack stack{size, top};
    const auto key = stack.pop();
    unsigned int hash = 2166136261u;
    for (wchar_t ch : key) hash = (hash ^ ch) * 16777619u;
    std::wstring name = L"Local\\RhineM11.Setup." + std::to_wstring(hash);
    setupMutex = CreateMutexW(nullptr, FALSE, name.c_str());
    bool acquired = setupMutex && GetLastError() != ERROR_ALREADY_EXISTS;
    if (!acquired && setupMutex) {
        CloseHandle(setupMutex);
        setupMutex = nullptr;
    }
    stack.result(acquired);
}

NSIS_EXPORT(BeginFiles) {
    Stack stack{size, top};
    auto key = stack.pop();
    transaction = new Transaction;
    bool success = transaction->snapshot(std::move(key));
    if (!success) {
        delete transaction;
        transaction = nullptr;
    }
    stack.result(success);
}

NSIS_EXPORT(PublishFile) {
    Stack stack{size, top};
    auto source = stack.pop();
    auto target = stack.pop();
    stack.result(transaction && transaction->publish(source, target));
}

NSIS_EXPORT(EndFiles) {
    Stack stack{size, top};
    bool commit = stack.pop() == L"1";
    bool registryChanged = stack.pop() == L"1";
    bool success = !transaction || transaction->finish(commit, registryChanged);
    delete transaction;
    transaction = nullptr;
    stack.result(success);
}

NSIS_EXPORT(RemoveData) {
    Stack stack{size, top};
    auto roaming = stack.pop();
    auto local = stack.pop();
    auto name = stack.pop();
    auto credential = stack.pop();
    if (!validRoot(roaming) || !validRoot(local) || name.empty() || name.find_first_of(L"\\/:") != std::wstring::npos ||
        name == L"." || name == L"..") {
        stack.result(false);
        return;
    }
    roaming += L"\\" + name;
    local += L"\\" + name;
    bool success = removeOwnedTree(roaming);
    if (_wcsicmp(roaming.c_str(), local.c_str())) success &= removeOwnedTree(local);
    if (success && !credential.empty() && !CredDeleteW(credential.c_str(), CRED_TYPE_GENERIC, 0))
        success = GetLastError() == ERROR_NOT_FOUND;
    stack.result(success);
}
