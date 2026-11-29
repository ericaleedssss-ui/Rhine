#pragma once

#define UNICODE
#define _UNICODE
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <string>

struct Node {
    Node* next;
    wchar_t text[1];
};

struct Stack {
    int size;
    Node** top;

    std::wstring pop() const {
        if (!*top) return {};
        Node* node = *top;
        std::wstring value = node->text;
        *top = node->next;
        GlobalFree(node);
        return value;
    }

    void push(const wchar_t* value) const {
        auto* node = static_cast<Node*>(GlobalAlloc(GPTR, sizeof(Node) + size * sizeof(wchar_t)));
        if (!node) return;
        lstrcpynW(node->text, value, size);
        node->next = *top;
        *top = node;
    }

    void result(bool success) const { push(success ? L"1" : L"0"); }
};

#define NSIS_EXPORT(name) \
    extern "C" __declspec(dllexport) void __cdecl name( \
        HWND parent, int size, wchar_t*, Node** top, void*)
