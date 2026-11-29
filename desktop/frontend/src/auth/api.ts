import { CurrentSession, Login, Logout, Register } from "../wailsjs/go/main/App";

// 登录状态由 Go 端持有，前端只拿到用户展示信息，不接触访问令牌或 refresh token。

export interface Account {
  email: string;
  name: string;
}

export interface RegisterInput {
  email: string;
  password: string;
  name: string;
}

export interface RestoredSession {
  account: Account | null;
  restoreError: string;
}

function messageOf(err: unknown): string {
  if (typeof err === "string") {
    return err;
  }
  if (err && typeof err === "object" && "message" in err) {
    return String((err as { message: unknown }).message);
  }
  return "操作失败，请稍后重试。";
}

export async function currentSession(): Promise<RestoredSession> {
  try {
    const session = await CurrentSession();
    if (!session.loggedIn || !session.user) {
      return { account: null, restoreError: session.restoreError ?? "" };
    }
    return {
      account: { email: session.user.email, name: session.user.name },
      restoreError: "",
    };
  } catch {
    // Wails 运行时不可用（例如在普通浏览器里打开开发服务器）时按未登录处理。
    return { account: null, restoreError: "" };
  }
}

export async function login(email: string, password: string): Promise<Account> {
  try {
    const user = await Login(email, password);
    return { email: user.email, name: user.name };
  } catch (err) {
    throw new Error(messageOf(err));
  }
}

export async function register(input: RegisterInput): Promise<Account> {
  try {
    const user = await Register(input.email, input.password, input.name);
    return { email: user.email, name: user.name };
  } catch (err) {
    throw new Error(messageOf(err));
  }
}

export async function logout(): Promise<void> {
  try {
    await Logout();
  } catch {
    // 运行时不可用时也允许前端清空显示状态。
  }
}
