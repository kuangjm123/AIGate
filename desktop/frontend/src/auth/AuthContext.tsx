import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import {
  currentSession,
  login as apiLogin,
  logout as apiLogout,
  register as apiRegister,
  type Account,
  type RegisterInput,
} from "./api";

interface AuthValue {
  account: Account | null;
  ready: boolean;
  restoreError: string;
  login: (email: string, password: string) => Promise<void>;
  register: (input: RegisterInput) => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [account, setAccount] = useState<Account | null>(null);
  const [restoreError, setRestoreError] = useState("");
  const [ready, setReady] = useState(false);

  useEffect(() => {
    let cancelled = false;
    currentSession()
      .then((restored) => {
        if (!cancelled) {
          setAccount(restored.account);
          setRestoreError(restored.restoreError);
        }
      })
      .catch(() => undefined)
      .finally(() => {
        if (!cancelled) {
          setReady(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const login = useCallback(async (email: string, password: string) => {
    setAccount(await apiLogin(email, password));
    setRestoreError("");
  }, []);

  const register = useCallback(async (input: RegisterInput) => {
    setAccount(await apiRegister(input));
    setRestoreError("");
  }, []);

  const logout = useCallback(async () => {
    await apiLogout();
    setAccount(null);
    setRestoreError("");
  }, []);

  const value = useMemo(
    () => ({ account, ready, restoreError, login, register, logout }),
    [account, ready, restoreError, login, register, logout],
  );

  return <AuthContext value={value}>{children}</AuthContext>;
}

export function useAuth(): AuthValue {
  const value = useContext(AuthContext);
  if (!value) {
    throw new Error("useAuth 必须在 AuthProvider 内使用");
  }
  return value;
}
