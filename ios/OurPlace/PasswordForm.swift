import Foundation

// Shared by the visible form and its submit path, so validation cannot silently disable a button.
struct PasswordForm {
    var username = ""
    var password = ""
    var confirmation = ""
    var registering = true
    var normalizedUsername: String { username.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() }
    var issues: [String] {
        var result: [String] = []
        if normalizedUsername.isEmpty { result.append("请输入用户名") }
        else if registering && !Input.validUsername(username) {
            result.append("用户名需3–32位，以英文字母开头，仅含英文字母、数字或下划线")
        } else if !registering && normalizedUsername.utf8.count > 128 { result.append("用户名过长，请检查输入") }
        if password.isEmpty { result.append("请输入密码") }
        else if password.contains("\0") { result.append("密码不能包含空字符") }
        else if password.utf8.count > 72 { result.append("密码最多72 UTF-8字节（当前\(password.utf8.count)字节），不会截断") }
        else if registering && password.utf8.count < 12 { result.append("注册密码至少12 UTF-8字节（当前\(password.utf8.count)字节）") }
        if registering {
            if confirmation.isEmpty { result.append("请再次输入密码") }
            else if confirmation != password { result.append("两次密码不一致") }
        }
        return result
    }
    mutating func setMode(_ value: Bool) {
        guard value != registering else { return }
        registering = value; password = ""; confirmation = ""
    }
    mutating func clearSecrets() { password = ""; confirmation = "" }
}
