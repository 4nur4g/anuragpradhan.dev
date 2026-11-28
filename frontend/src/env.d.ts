declare namespace App {
  interface Locals {
    /** A valid admin session came with the request (src/middleware.ts). */
    admin: boolean;
    /** A valid ?print= token came with the request: the resume version to
     *  render for the PDF printer (src/lib/print.ts). */
    printVersion?: number;
  }
}
