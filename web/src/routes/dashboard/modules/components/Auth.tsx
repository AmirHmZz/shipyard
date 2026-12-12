import { useAuthForm } from "../hooks";
import { AuthBrand } from "./AuthBrand";
import { AuthForm } from "./AuthForm";
export function Auth() {
  const controller = useAuthForm();
  return (
    <div className="grid min-h-dvh grid-cols-1 bg-card lg:grid-cols-[1fr_1.1fr]">
      <AuthBrand />
      <div className="flex min-w-0 items-center justify-center px-5 py-8 sm:p-12">
        <AuthForm controller={controller} />
      </div>
    </div>
  );
}
