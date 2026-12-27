export const BANNED_ERROR = "BANNED_USER";

export const BANNED_MESSAGE =
  "Your account has been banned. Contact support if you think this is a mistake.";

export const BANNED_SIGN_IN_PATH = `/sign-in?error=${BANNED_ERROR}`;

export interface BannableUser {
  banExpires?: Date | string | null;
  banned?: boolean | null;
}

export const isBanned = (
  user: BannableUser | null | undefined,
  now = new Date()
): boolean =>
  Boolean(user?.banned) &&
  (!user?.banExpires || new Date(user.banExpires) > now);
