const CONTENT_CONTAINER_CLASS =
  "w-full mx-auto px-4 sm:px-6 lg:px-8 2xl:px-10 lg:max-w-7xl 2xl:max-w-[1640px]";
const ACCOUNT360_CONTENT_CONTAINER_CLASS =
  "w-full max-w-none mx-0 px-0 sm:px-0 lg:px-0 h-full";

export function getMainContentContainerClass(pathname: string): string {
  if (pathname === "/account360" || pathname.startsWith("/account360/")) {
    return ACCOUNT360_CONTENT_CONTAINER_CLASS;
  }
  return CONTENT_CONTAINER_CLASS;
}
