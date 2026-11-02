// Prints the scrypt hash of a password for ADMIN_PASSWORD_HASH (infra/.env).
// The password is read without echoing it and never written anywhere.
//
//   pnpm --filter anuragpradhan-web admin:hash-password
import { createInterface } from "node:readline";
import { hashPassword } from "../src/lib/auth.ts";

function ask(prompt: string): Promise<string> {
  return new Promise((resolve) => {
    const rl = createInterface({ input: process.stdin, output: process.stdout, terminal: true });
    // Echo nothing after the prompt.
    (rl as unknown as { _writeToOutput: (s: string) => void })._writeToOutput = (s) => {
      if (s.startsWith(prompt)) process.stdout.write(prompt);
    };
    rl.question(prompt, (answer) => {
      rl.close();
      process.stdout.write("\n");
      resolve(answer);
    });
  });
}

const password = process.stdin.isTTY ? await ask("Password: ") : (await new Response(process.stdin as unknown as ReadableStream).text()).trimEnd();
if (password.length < 12) {
  console.error("Use at least 12 characters.");
  process.exit(1);
}
if (process.stdin.isTTY && (await ask("Again: ")) !== password) {
  console.error("They don't match.");
  process.exit(1);
}
console.log(await hashPassword(password));
