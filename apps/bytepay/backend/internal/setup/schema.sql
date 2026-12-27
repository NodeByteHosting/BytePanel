-- BytePay base schema and default data. Generated from the Laravel migrations and
-- seeders; see "Regenerating the base schema" in DEPLOY.md. Do not edit by hand.

/*!40101 SET @OLD_CHARACTER_SET_CLIENT=@@CHARACTER_SET_CLIENT */;
/*!40101 SET @OLD_CHARACTER_SET_RESULTS=@@CHARACTER_SET_RESULTS */;
/*!40101 SET @OLD_COLLATION_CONNECTION=@@COLLATION_CONNECTION */;
/*!40101 SET NAMES utf8mb4 */;
/*!40103 SET @OLD_TIME_ZONE=@@TIME_ZONE */;
/*!40103 SET TIME_ZONE='+00:00' */;
/*!40014 SET @OLD_UNIQUE_CHECKS=@@UNIQUE_CHECKS, UNIQUE_CHECKS=0 */;
/*!40014 SET @OLD_FOREIGN_KEY_CHECKS=@@FOREIGN_KEY_CHECKS, FOREIGN_KEY_CHECKS=0 */;
/*!40101 SET @OLD_SQL_MODE=@@SQL_MODE, SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;
/*!40111 SET @OLD_SQL_NOTES=@@SQL_NOTES, SQL_NOTES=0 */;
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `api_keys` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `permissions` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`permissions`)),
  `token` varchar(255) NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `type` varchar(255) DEFAULT NULL,
  `ip_addresses` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`ip_addresses`)),
  `last_used_at` datetime DEFAULT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT 1,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `api_keys_token_unique` (`token`),
  KEY `api_keys_user_id_foreign` (`user_id`),
  CONSTRAINT `api_keys_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE ON UPDATE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `audit_logs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `action` varchar(255) NOT NULL,
  `description` varchar(255) DEFAULT NULL,
  `model_type` varchar(255) NOT NULL,
  `model_id` bigint(20) unsigned NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `changes` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`changes`)),
  `ip_address` varchar(255) DEFAULT NULL,
  `user_agent` varchar(255) DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `audit_logs_model_type_model_id_index` (`model_type`,`model_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `audits` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_type` varchar(255) DEFAULT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `event` varchar(255) NOT NULL,
  `auditable_type` varchar(255) NOT NULL,
  `auditable_id` bigint(20) unsigned NOT NULL,
  `old_values` text DEFAULT NULL,
  `new_values` text DEFAULT NULL,
  `url` text DEFAULT NULL,
  `ip_address` varchar(45) DEFAULT NULL,
  `user_agent` varchar(1023) DEFAULT NULL,
  `tags` varchar(255) DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `audits_auditable_type_auditable_id_index` (`auditable_type`,`auditable_id`),
  KEY `audits_user_id_user_type_index` (`user_id`,`user_type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `billing_agreements` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `ulid` char(26) NOT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `gateway_id` bigint(20) unsigned NOT NULL,
  `name` varchar(255) NOT NULL,
  `type` varchar(255) DEFAULT NULL,
  `expiry` date DEFAULT NULL,
  `external_reference` varchar(255) NOT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `billing_agreements_ulid_unique` (`ulid`),
  UNIQUE KEY `billing_agreements_external_reference_unique` (`external_reference`),
  KEY `billing_agreements_user_id_foreign` (`user_id`),
  KEY `billing_agreements_gateway_id_foreign` (`gateway_id`),
  CONSTRAINT `billing_agreements_gateway_id_foreign` FOREIGN KEY (`gateway_id`) REFERENCES `extensions` (`id`) ON DELETE CASCADE,
  CONSTRAINT `billing_agreements_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `bytepay_jobs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `kind` varchar(64) NOT NULL,
  `payload` text NOT NULL,
  `attempts` int(10) unsigned NOT NULL DEFAULT 0,
  `reserved_by` varchar(64) DEFAULT NULL,
  `reserved_at` datetime DEFAULT NULL,
  `available_at` datetime NOT NULL,
  `created_at` datetime NOT NULL,
  PRIMARY KEY (`id`),
  KEY `bytepay_jobs_reserved_at_available_at_index` (`reserved_at`,`available_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `cart_items` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `cart_id` bigint(20) unsigned NOT NULL,
  `product_id` bigint(20) unsigned DEFAULT NULL,
  `plan_id` bigint(20) unsigned DEFAULT NULL,
  `config_options` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`config_options`)),
  `checkout_config` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`checkout_config`)),
  `quantity` int(11) NOT NULL DEFAULT 1,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `cart_items_cart_id_foreign` (`cart_id`),
  KEY `cart_items_product_id_foreign` (`product_id`),
  KEY `cart_items_plan_id_foreign` (`plan_id`),
  CONSTRAINT `cart_items_cart_id_foreign` FOREIGN KEY (`cart_id`) REFERENCES `carts` (`id`) ON DELETE CASCADE,
  CONSTRAINT `cart_items_plan_id_foreign` FOREIGN KEY (`plan_id`) REFERENCES `plans` (`id`) ON DELETE CASCADE,
  CONSTRAINT `cart_items_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `carts` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `ulid` char(26) NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `coupon_id` bigint(20) unsigned DEFAULT NULL,
  `currency_code` varchar(3) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `carts_ulid_unique` (`ulid`),
  KEY `carts_user_id_foreign` (`user_id`),
  KEY `carts_coupon_id_foreign` (`coupon_id`),
  CONSTRAINT `carts_coupon_id_foreign` FOREIGN KEY (`coupon_id`) REFERENCES `coupons` (`id`) ON DELETE SET NULL,
  CONSTRAINT `carts_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `categories` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `slug` varchar(255) NOT NULL,
  `name` varchar(255) NOT NULL,
  `description` text DEFAULT NULL,
  `image` varchar(255) DEFAULT NULL,
  `parent_id` bigint(20) unsigned DEFAULT NULL,
  `full_slug` text DEFAULT NULL,
  `sort` tinyint(3) unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `categories_slug_unique` (`slug`),
  KEY `categories_parent_id_foreign` (`parent_id`),
  CONSTRAINT `categories_parent_id_foreign` FOREIGN KEY (`parent_id`) REFERENCES `categories` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `config_option_products` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `config_option_id` bigint(20) unsigned NOT NULL,
  `product_id` bigint(20) unsigned NOT NULL,
  PRIMARY KEY (`id`),
  KEY `config_option_products_config_option_id_foreign` (`config_option_id`),
  KEY `config_option_products_product_id_foreign` (`product_id`),
  CONSTRAINT `config_option_products_config_option_id_foreign` FOREIGN KEY (`config_option_id`) REFERENCES `config_options` (`id`) ON DELETE CASCADE,
  CONSTRAINT `config_option_products_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `config_options` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `description` text DEFAULT NULL,
  `env_variable` varchar(255) DEFAULT NULL,
  `type` varchar(255) DEFAULT NULL,
  `sort` tinyint(3) unsigned DEFAULT NULL,
  `hidden` tinyint(1) NOT NULL DEFAULT 0,
  `upgradable` tinyint(1) NOT NULL DEFAULT 0,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `parent_id` bigint(20) unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `config_options_parent_id_foreign` (`parent_id`),
  CONSTRAINT `config_options_parent_id_foreign` FOREIGN KEY (`parent_id`) REFERENCES `config_options` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `coupon_products` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `coupon_id` bigint(20) unsigned NOT NULL,
  `product_id` bigint(20) unsigned NOT NULL,
  PRIMARY KEY (`id`),
  KEY `coupon_products_coupon_id_foreign` (`coupon_id`),
  KEY `coupon_products_product_id_foreign` (`product_id`),
  CONSTRAINT `coupon_products_coupon_id_foreign` FOREIGN KEY (`coupon_id`) REFERENCES `coupons` (`id`) ON DELETE CASCADE,
  CONSTRAINT `coupon_products_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `coupons` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `type` varchar(255) NOT NULL,
  `applies_to` varchar(255) NOT NULL DEFAULT 'all',
  `recurring` int(11) DEFAULT NULL,
  `code` varchar(255) NOT NULL,
  `value` decimal(17,2) DEFAULT NULL,
  `max_uses` int(11) DEFAULT NULL,
  `max_uses_per_user` int(11) DEFAULT NULL,
  `starts_at` datetime DEFAULT NULL,
  `expires_at` datetime DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `credits` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `currency_code` varchar(3) NOT NULL,
  `amount` decimal(17,2) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `credits_user_id_foreign` (`user_id`),
  CONSTRAINT `credits_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `cron_stats` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `key` varchar(255) NOT NULL,
  `value` int(11) NOT NULL DEFAULT 0,
  `date` date NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `cron_stats_date_index` (`date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `currencies` (
  `code` varchar(3) NOT NULL,
  `name` varchar(255) NOT NULL,
  `prefix` varchar(255) DEFAULT NULL,
  `suffix` varchar(255) DEFAULT NULL,
  `format` enum('1.000,00','1,000.00','1 000,00','1 000.00') NOT NULL DEFAULT '1.000,00',
  PRIMARY KEY (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

INSERT INTO `currencies` (`code`, `name`, `prefix`, `suffix`, `format`) VALUES ('USD','US Dollar','$','','1,000.00');
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `custom_properties` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `description` varchar(255) DEFAULT NULL,
  `key` varchar(255) NOT NULL,
  `type` varchar(255) NOT NULL,
  `model` varchar(255) NOT NULL,
  `validation` varchar(255) DEFAULT NULL,
  `allowed_values` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`allowed_values`)),
  `non_editable` tinyint(1) NOT NULL,
  `required` tinyint(1) NOT NULL,
  `show_on_invoice` tinyint(1) NOT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `custom_properties_key_unique` (`key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `debug_logs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `type` varchar(255) NOT NULL,
  `context` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL CHECK (json_valid(`context`)),
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `email_logs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `subject` varchar(255) NOT NULL,
  `to` varchar(255) NOT NULL,
  `body` longtext NOT NULL,
  `sent_at` timestamp NULL DEFAULT NULL,
  `status` varchar(255) NOT NULL DEFAULT 'pending',
  `error` text DEFAULT NULL,
  `job_uuid` varchar(255) DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `email_logs_user_id_foreign` (`user_id`),
  CONSTRAINT `email_logs_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `extensions` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `extension` varchar(255) NOT NULL,
  `type` varchar(255) NOT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT 0,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `deleted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `extensions_enabled_type_index` (`enabled`,`type`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `failed_jobs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `uuid` varchar(255) NOT NULL,
  `connection` text NOT NULL,
  `queue` text NOT NULL,
  `payload` longtext NOT NULL,
  `exception` longtext NOT NULL,
  `failed_at` timestamp NOT NULL DEFAULT current_timestamp(),
  PRIMARY KEY (`id`),
  UNIQUE KEY `failed_jobs_uuid_unique` (`uuid`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `fraud_checks` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `order_id` bigint(20) unsigned DEFAULT NULL,
  `context` varchar(20) NOT NULL,
  `status` varchar(10) NOT NULL,
  `score` tinyint(3) unsigned DEFAULT NULL,
  `reference` varchar(255) DEFAULT NULL,
  `ip_address` varchar(45) DEFAULT NULL,
  `response` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`response`)),
  `decision` varchar(20) DEFAULT NULL,
  `decided_by` bigint(20) unsigned DEFAULT NULL,
  `decided_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `fraud_checks_user_id_foreign` (`user_id`),
  KEY `fraud_checks_order_id_foreign` (`order_id`),
  KEY `fraud_checks_decided_by_foreign` (`decided_by`),
  KEY `fraud_checks_status_decision_index` (`status`,`decision`),
  CONSTRAINT `fraud_checks_decided_by_foreign` FOREIGN KEY (`decided_by`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `fraud_checks_order_id_foreign` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE SET NULL,
  CONSTRAINT `fraud_checks_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `invoice_items` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `invoice_id` bigint(20) unsigned NOT NULL,
  `price` decimal(17,2) NOT NULL,
  `quantity` int(11) NOT NULL DEFAULT 1,
  `description` varchar(255) DEFAULT NULL,
  `reference_type` varchar(255) DEFAULT NULL,
  `reference_id` bigint(20) unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `invoice_items_invoice_id_foreign` (`invoice_id`),
  KEY `invoice_items_reference_type_reference_id_index` (`reference_type`,`reference_id`),
  CONSTRAINT `invoice_items_invoice_id_foreign` FOREIGN KEY (`invoice_id`) REFERENCES `invoices` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `invoice_snapshots` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) DEFAULT NULL,
  `properties` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`properties`)),
  `tax_name` varchar(255) DEFAULT NULL,
  `tax_rate` decimal(5,2) DEFAULT NULL,
  `tax_country` varchar(255) DEFAULT NULL,
  `bill_to` text DEFAULT NULL,
  `invoice_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `invoice_snapshots_invoice_id_foreign` (`invoice_id`),
  CONSTRAINT `invoice_snapshots_invoice_id_foreign` FOREIGN KEY (`invoice_id`) REFERENCES `invoices` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `invoice_transactions` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `invoice_id` bigint(20) unsigned NOT NULL,
  `gateway_id` bigint(20) unsigned DEFAULT NULL,
  `amount` decimal(17,2) NOT NULL,
  `fee` decimal(17,2) DEFAULT NULL,
  `transaction_id` varchar(255) DEFAULT NULL,
  `status` varchar(255) NOT NULL DEFAULT 'succeeded',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `is_credit_transaction` tinyint(1) NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  KEY `invoice_transactions_invoice_id_foreign` (`invoice_id`),
  KEY `invoice_transactions_gateway_id_foreign` (`gateway_id`),
  CONSTRAINT `invoice_transactions_gateway_id_foreign` FOREIGN KEY (`gateway_id`) REFERENCES `extensions` (`id`) ON DELETE SET NULL,
  CONSTRAINT `invoice_transactions_invoice_id_foreign` FOREIGN KEY (`invoice_id`) REFERENCES `invoices` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `invoices` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `number` varchar(255) DEFAULT NULL,
  `status` varchar(255) NOT NULL DEFAULT 'pending',
  `due_at` date DEFAULT NULL,
  `currency_code` varchar(3) NOT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `invoices_number_unique` (`number`),
  KEY `invoices_user_id_foreign` (`user_id`),
  KEY `invoices_status_index` (`status`),
  CONSTRAINT `invoices_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `job_batches` (
  `id` varchar(255) NOT NULL,
  `name` varchar(255) NOT NULL,
  `total_jobs` int(11) NOT NULL,
  `pending_jobs` int(11) NOT NULL,
  `failed_jobs` int(11) NOT NULL,
  `failed_job_ids` longtext NOT NULL,
  `options` mediumtext DEFAULT NULL,
  `cancelled_at` int(11) DEFAULT NULL,
  `created_at` int(11) NOT NULL,
  `finished_at` int(11) DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `jobs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `queue` varchar(255) NOT NULL,
  `payload` longtext NOT NULL,
  `attempts` tinyint(3) unsigned NOT NULL,
  `reserved_at` int(10) unsigned DEFAULT NULL,
  `available_at` int(10) unsigned NOT NULL,
  `created_at` int(10) unsigned NOT NULL,
  PRIMARY KEY (`id`),
  KEY `jobs_queue_index` (`queue`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `looking_glass_locations` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `source` varchar(20) NOT NULL DEFAULT 'manual',
  `source_key` varchar(255) DEFAULT NULL,
  `name` varchar(255) NOT NULL,
  `country_code` char(2) DEFAULT NULL,
  `city` varchar(255) DEFAULT NULL,
  `services` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`services`)),
  `nodes_count` int(10) unsigned NOT NULL DEFAULT 0,
  `test_host` varchar(255) DEFAULT NULL,
  `ipv4` varchar(45) DEFAULT NULL,
  `ipv6` varchar(45) DEFAULT NULL,
  `ping_url` varchar(500) DEFAULT NULL,
  `test_files` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`test_files`)),
  `enabled` tinyint(1) NOT NULL DEFAULT 0,
  `sort` smallint(5) unsigned NOT NULL DEFAULT 0,
  `synced_at` timestamp NULL DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `looking_glass_locations_source_key_unique` (`source_key`),
  KEY `looking_glass_locations_enabled_sort_index` (`enabled`,`sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `migrations` (
  `id` int(10) unsigned NOT NULL AUTO_INCREMENT,
  `migration` varchar(255) NOT NULL,
  `batch` int(11) NOT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (1,'0001_01_01_000002_create_jobs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (2,'2024_02_15_122223_create_roles_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (3,'2024_02_15_122224_create_users_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (4,'2024_02_15_122225_create_settings_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (5,'2024_02_15_122227_create_extensions_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (6,'2024_02_15_122228_create_categories_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (7,'2024_02_15_122231_create_products_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (8,'2024_02_15_122232_create_currencies_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (9,'2024_02_15_122233_create_plans_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (10,'2024_02_15_122235_create_prices_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (11,'2024_04_20_111206_create_audit_logs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (12,'2024_06_19_143154_create_config_options_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (13,'2024_06_27_122914_create_config_option_products_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (14,'2024_07_02_190049_create_tax_rates_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (15,'2024_07_05_142906_create_coupons_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (16,'2024_07_05_143848_create_orders_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (17,'2024_07_05_143851_create_services_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (18,'2024_07_05_143855_create_service_configs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (19,'2024_07_05_144020_create_invoices_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (20,'2024_07_05_144024_create_invoice_items_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (21,'2024_07_10_203119_create_invoice_transactions_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (22,'2024_07_13_121420_create_coupon_products_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (23,'2024_07_15_134223_create_custom_properties_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (24,'2024_07_15_134515_create_properties_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (25,'2024_08_09_120929_create_tickets_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (26,'2024_08_09_120938_create_ticket_messages_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (27,'2024_08_13_185122_create_email_templates_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (28,'2024_08_22_094747_create_email_logs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (29,'2024_09_13_193832_create_oauth_auth_codes_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (30,'2024_09_13_193833_create_oauth_access_tokens_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (31,'2024_09_13_193834_create_oauth_refresh_tokens_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (32,'2024_09_13_193835_create_oauth_clients_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (33,'2024_09_13_193836_create_oauth_personal_access_clients_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (34,'2024_09_16_171549_create_service_cancellations_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (35,'2024_09_16_171555_create_service_upgrades_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (36,'2024_09_17_111932_create_product_upgrades_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (37,'2024_12_26_185218_create_credits_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (38,'2025_02_24_052318_make_invoice_nullable_in_service_upgrades',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (39,'2025_03_07_190949_create_debug_logs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (40,'2025_03_11_205629_add_hidden_to_products',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (41,'2025_04_25_064729_add_number_to_invoices',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (42,'2025_05_22_073500_add_max_uses_per_user_to_coupons_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (43,'2025_06_04_132119_create_api_keys_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (44,'2025_06_20_101701_add_upgradable_to_config_options',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (45,'2025_06_30_092448_cascade_config_value_id_on_service_configs',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (46,'2025_07_31_165713_create_ticket_message_attachments_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (47,'2025_08_02_150516_create_ticket_mail_logs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (48,'2025_08_04_181811_add_ticket_mail_log_id_to_ticket_messages',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (49,'2025_08_15_100111_change_gateway_id_on_invoice_transactions',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (50,'2025_08_15_132711_create_audits_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (51,'2025_09_03_190940_add_name_to_currencies',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (52,'2025_09_12_163530_make_number_nullable_on_invoices',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (53,'2025_09_16_130604_create_invoice_snapshots_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (54,'2025_09_19_140421_create_cron_stats_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (55,'2025_09_20_185200_add_applies_to_to_coupons',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (56,'2025_09_26_102234_create_carts_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (57,'2025_09_26_102237_create_cart_items_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (58,'2025_09_27_182553_create_billing_agreements_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (59,'2025_09_29_100814_add_deleted_at_to_extensions',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (60,'2025_09_29_113738_add_billing_agreement_id_to_services',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (61,'2025_09_30_100549_add_status_to_invoice_transactions',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (62,'2025_10_04_183152_rename_email_templates_to_notification_templates_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (63,'2025_10_06_161337_create_notification_preferences_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (64,'2025_10_07_195108_create_notification_subscriptions_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (65,'2025_10_08_193743_create_notifications_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (66,'2025_10_14_140749_add_is_credit_transaction_to_invoice_transactions',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (67,'2025_10_27_210931_create_user_authentication_logs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (68,'2025_11_02_103925_add_description_to_config_options_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (69,'2025_12_13_125749_create_user_sessions_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (70,'2025_12_15_205656_drop_remember_token_from_users',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (71,'2025_12_17_125349_add_label_to_services',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (72,'2026_07_05_000001_add_performance_indexes',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (73,'2026_10_02_000001_add_token_hash_to_user_sessions_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (74,'2026_10_03_000001_create_looking_glass_locations_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (75,'2026_10_03_000002_rename_rustfs_extension_to_object_storage',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (76,'2026_10_17_000001_create_fraud_checks_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (77,'2026_10_31_000001_add_staff_ticket_message_template',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (78,'2026_10_31_000002_create_bytepay_jobs_table',1);
INSERT INTO `migrations` (`id`, `migration`, `batch`) VALUES (79,'2026_10_31_000003_fix_login_notification_link',1);
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `notification_preferences` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `notification_template_id` bigint(20) unsigned NOT NULL,
  `mail_enabled` tinyint(1) NOT NULL DEFAULT 1,
  `in_app_enabled` tinyint(1) NOT NULL DEFAULT 1,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `notification_preferences_user_id_foreign` (`user_id`),
  KEY `notification_preferences_notification_template_id_foreign` (`notification_template_id`),
  CONSTRAINT `notification_preferences_notification_template_id_foreign` FOREIGN KEY (`notification_template_id`) REFERENCES `notification_templates` (`id`) ON DELETE CASCADE,
  CONSTRAINT `notification_preferences_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `notification_subscriptions` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `endpoint` varchar(255) NOT NULL,
  `p256dh_key` text NOT NULL,
  `auth_key` text NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `notification_subscriptions_endpoint_unique` (`endpoint`),
  KEY `notification_subscriptions_user_id_foreign` (`user_id`),
  CONSTRAINT `notification_subscriptions_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `notification_templates` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `key` varchar(255) NOT NULL,
  `subject` varchar(255) NOT NULL,
  `in_app_title` varchar(255) DEFAULT NULL,
  `enabled` tinyint(1) NOT NULL DEFAULT 1,
  `mail_enabled` enum('force','choice_on','choice_off','never') NOT NULL DEFAULT 'choice_on',
  `in_app_enabled` enum('force','choice_on','choice_off','never') NOT NULL DEFAULT 'choice_on',
  `body` text NOT NULL,
  `in_app_body` text DEFAULT NULL,
  `edit_preference_message` varchar(255) DEFAULT NULL,
  `in_app_url` varchar(255) DEFAULT NULL,
  `cc` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`cc`)),
  `bcc` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`bcc`)),
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `email_templates_key_unique` (`key`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (1,'staff_ticket_message','[Ticket #{{ $ticketMessage->ticket_id }}] {{ $is_new ? \"New ticket\" : \"Customer reply\" }}: {{ $ticketMessage->ticket->subject }}','{{ $is_new ? \"New ticket\" : \"Customer reply\" }} #{{ $ticketMessage->ticket_id }}',1,'choice_on','choice_on','# {{ $is_new ? \'New ticket\' : \'New customer reply\' }}\n\n{{ $ticketMessage->user->name }} ({{ $ticketMessage->user->email }}) {{ $is_new ? \'opened a ticket\' : \'replied to a ticket\' }}.\n\n- Ticket: #{{ $ticketMessage->ticket_id }} {{ $ticketMessage->ticket->subject }}\n- Priority: {{ ucfirst($ticketMessage->ticket->priority) }}\n@if($ticketMessage->ticket->department)\n- Department: {{ $ticketMessage->ticket->department }}\n@endif\n\n**Message**\n{!! Str::markdown($ticketMessage->message, [\n    \'html_input\' => \'strip\',\n    \'allow_unsafe_links\' => false,\n]) !!}\n\n@if($url)\n<div class=\"action\">\n    <a class=\"button button-primary\" href=\"{{ $url }}\">View ticket</a>\n</div>\n@endif','{{ $ticketMessage->user->name }}: {{ $ticketMessage->ticket->subject }}','Notify me (staff) about new tickets and customer replies','{{ $url ?? \"\" }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (2,'new_login_detected','New login detected','New login detected',1,'force','choice_off','# New login detected  \n            \nA new login was detected on your account.\n            \n- IP: {{ $ip }}  \n- Device: {{ $device }}\n- Time: {{ $time }}\n\n**If this was you**  \nYou can ignore this message, there is no need to take any action.\n            \n**If this wasn\'t you**  \nPlease reset your password [here]({{ route(\'password.request\') }}).','A new login was detected on your account from IP: {{ $ip }} using {{ $device }} at {{ $time }}.','Alert me about new login attempts','{{ \\App\\Support\\PanelUrl::to(\"/account/security\") ?? url(\"/\") }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (3,'new_invoice_created','New invoice created','New invoice created',1,'choice_on','choice_on','# New invoice created  \n            \nA new invoice was created on your account.\n            \nTotal amount: **{{ $total }}**\n            \n            \n<div class=\"table\">  \n            \n|   Item   | Quantity |  Price   |  \n| :------: | :------: | :------: |\n@foreach ($items as $item)\n| {{ $item->description }} | {{ $item->quantity }} | {{ $item->price }} |\n@endforeach\n</div>\n            \n<div class=\"action\">\n	<a class=\"button button-blue\" href=\"{{ route(\'invoices.show\', $invoice) }}\">\n		Go to invoice\n	</a>\n</div>\n            \n@if($has_subscription)\nYou have a active subscription, the invoice will be automatically paid.\n@endif','A new invoice was created on your account with total amount: {{ $total }}.','Notify me about new invoices','{{ route(\"invoices.show\", $invoice) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (4,'invoice_paid','Invoice paid','Invoice paid',1,'choice_on','choice_on','# Invoice paid  \n            \nYour invoice has been successfully paid.\n            \nTotal amount: **{{ $invoice->formattedTotal }}**\n            \nYou can view your invoice details by clicking the button below.\n            \n<div class=\"action\">\n	<a class=\"button button-blue\" href=\"{{ route(\'invoices.show\', $invoice) }}\">\n		View Invoice\n	</a>\n</div>','Your invoice #{{ $invoice->id }} has been successfully paid with total amount: {{ $invoice->formattedTotal }}.','Notify me about successful payments','{{ route(\"invoices.show\", $invoice) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (5,'invoice_payment_failed','Invoice payment failed','Invoice payment failed',1,'choice_on','choice_on','# Invoice payment failed  \n\nYour invoice payment has failed.\n\nTotal amount: **{{ $invoice->formattedTotal }}**\n            \nPlease pay the invoice to avoid service interruptions.\n            \n<div class=\"action\">\n	<a class=\"button button-blue\" href=\"{{ route(\'invoices.show\', $invoice) }}\">\n		Pay Invoice\n	</a>\n</div>','Your invoice #{{ $invoice->id }} payment has failed. Please pay the invoice to avoid service interruptions.','Alert me about payment failures','{{ route(\"invoices.show\", $invoice) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (6,'new_order_created','New order created','New order created',1,'choice_on','choice_on','# New order created\n\nA new order was created on your account.\n\n**Order details**\n<div class=\"table\">  \n            \n|   Item   | Quantity |  Price   |  \n| :------: | :------: | :------: |\n@foreach ($items as $item)\n| {{ $item->product->name }} | {{ $item->quantity }} | {{ $item->formattedPrice }} |\n@endforeach\n</div>','A new order was created on your account.','Send me order confirmations','{{ route(\"services\") }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (7,'new_server_created','Service activated','Service activated',1,'force','choice_on','# Service activated\n\nYour service has been activated.\n\n**Service details**\n- Name: {{ $service->product->name }}\n\n@isset($service->product->email_template)\n**Service information**  \n{!! Str::markdown(Illuminate\\View\\Compilers\\BladeCompiler::render($service->product->email_template, get_defined_vars()[\'__data\'])) !!}\n@endisset','Your service {{ $service->product->name }} has been activated.','Notify me about new service activations','{{ route(\"services.show\", $service) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (8,'server_suspended','Service suspended','Service suspended',1,'force','choice_on','# Service suspended\n\nYour service has been suspended due to a payment failure.\n\n**Service details**\n- Name: {{ $service->product->name }}\n\nPlease pay the invoice to reactivate the service.','Your service {{ $service->product->name }} has been suspended due to a payment failure. Please pay the invoice to reactivate the service.','Alert me about service suspensions','{{ route(\"services.show\", $service) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (9,'server_terminated','Service terminated','Server terminated',1,'force','choice_on','# Service terminated\n\nYour service has been terminated.\n\n**Service details**\n- Name: {{ $service->product->name }}\n\nDo you consider it a mistake?\n<div class=\"action\">\n	<a class=\"button button-blue\" href=\"{{ route(\'tickets.create\') }}\">\n		Contact us\n	</a>\n</div>','Your server {{ $service->product->name }} has been terminated.','Alert me about service terminations','{{ route(\"services.show\", $service) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (10,'new_ticket_message','[Ticket #{{ $ticketMessage->ticket_id }}] New reply','New ticket reply',1,'choice_on','choice_on','# New ticket reply\n\n{{ $ticketMessage->user->name }} replied to your ticket.\n\n**Message**\n{!! Str::markdown($ticketMessage->message, [\n    \'html_input\' => \'strip\',\n    \'allow_unsafe_links\' => false,\n]) !!}','You have a new reply on your ticket #{{ $ticketMessage->ticket_id }}.','Notify me about ticket replies','{{ route(\"tickets.show\", $ticketMessage->ticket_id) }}',NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (12,'email_verification','Email verification',NULL,1,'force','never','# Email verification\nPlease verify your email address by clicking the link below.\n<div class=\"action\">\n    <a class=\"button button-blue\" href=\"{{ $url }}\">\n        Verify email\n    </a>\n</div>\nThis link will expire in 60 minutes.\nIf you did not create an account, you can ignore this email.',NULL,NULL,NULL,NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (13,'password_reset','Password reset',NULL,1,'force','never','# Password reset\nYou are receiving this email because we received a password reset request for your account.\n\n**Reset password**\n<div class=\"action\">\n	<a class=\"button button-blue\" href=\"{{ $url }}\">\n		Reset password\n	</a>\n</div>\n\nThis password reset link will expire in 60 minutes.\n\nIf you did not request a password reset, no further action is required.',NULL,NULL,NULL,NULL,NULL,NULL,NULL);
INSERT INTO `notification_templates` (`id`, `key`, `subject`, `in_app_title`, `enabled`, `mail_enabled`, `in_app_enabled`, `body`, `in_app_body`, `edit_preference_message`, `in_app_url`, `cc`, `bcc`, `created_at`, `updated_at`) VALUES (14,'service_cancellation_received','Service cancellation received','Service cancellation received',1,'choice_on','choice_on','# Server Cancellation Received\n\nWe\'re sorry to see you go! Your server cancellation has been successfully received.\n\n**Cancellation Details**\n- Server: {{ $service->product->name }}\n@if($cancellation->reason)\n- Reason: {{ $cancellation->reason }}\n@endif\n- Requested at: {{ $cancellation->created_at->format(\'F j, Y, g:i A\') }}\n\n@if($cancellation->type === \'end_of_period\')\nYour server will remain active until {{ $service->expires_at->format(\'F j, Y\') }} (end of your current billing period).\n@else\nYour server has been terminated immediately.\n@endif\n','Your server cancellation has been successfully received.','Notify me about service cancellations','{{ route(\"services.show\", $service) }}',NULL,NULL,NULL,NULL);
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `notifications` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `title` varchar(255) NOT NULL,
  `body` text NOT NULL,
  `url` varchar(255) DEFAULT NULL,
  `read_at` timestamp NULL DEFAULT NULL,
  `show_in_app` tinyint(1) NOT NULL DEFAULT 1,
  `show_as_push` tinyint(1) NOT NULL DEFAULT 1,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `notifications_user_id_created_at_index` (`user_id`,`created_at`),
  CONSTRAINT `notifications_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `oauth_access_tokens` (
  `id` varchar(100) NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `client_id` uuid NOT NULL,
  `name` varchar(255) DEFAULT NULL,
  `scopes` text DEFAULT NULL,
  `revoked` tinyint(1) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `expires_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `oauth_access_tokens_user_id_index` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `oauth_auth_codes` (
  `id` varchar(100) NOT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `client_id` uuid NOT NULL,
  `scopes` text DEFAULT NULL,
  `revoked` tinyint(1) NOT NULL,
  `expires_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `oauth_auth_codes_user_id_index` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `oauth_clients` (
  `id` uuid NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `name` varchar(255) NOT NULL,
  `secret` varchar(100) DEFAULT NULL,
  `provider` varchar(255) DEFAULT NULL,
  `redirect` text NOT NULL,
  `personal_access_client` tinyint(1) NOT NULL,
  `password_client` tinyint(1) NOT NULL,
  `revoked` tinyint(1) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `oauth_clients_user_id_index` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `oauth_personal_access_clients` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `client_id` uuid NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `oauth_refresh_tokens` (
  `id` varchar(100) NOT NULL,
  `access_token_id` varchar(100) NOT NULL,
  `revoked` tinyint(1) NOT NULL,
  `expires_at` datetime DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `oauth_refresh_tokens_access_token_id_index` (`access_token_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `orders` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `currency_code` varchar(3) NOT NULL,
  `fraud_hold` tinyint(1) NOT NULL DEFAULT 0,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `orders_user_id_foreign` (`user_id`),
  CONSTRAINT `orders_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `password_reset_tokens` (
  `email` varchar(255) NOT NULL,
  `token` varchar(255) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`email`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `plans` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) DEFAULT NULL,
  `priceable_type` varchar(255) NOT NULL,
  `priceable_id` bigint(20) unsigned NOT NULL,
  `type` enum('free','one-time','recurring') NOT NULL,
  `billing_period` int(11) DEFAULT NULL,
  `billing_unit` enum('hour','day','week','month','year') DEFAULT NULL,
  `sort` tinyint(3) unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `plans_priceable_type_priceable_id_index` (`priceable_type`,`priceable_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `prices` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `price` decimal(17,2) DEFAULT NULL,
  `setup_fee` decimal(17,2) DEFAULT NULL,
  `currency_code` varchar(3) NOT NULL,
  `plan_id` bigint(20) unsigned DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `prices_plan_id_index` (`plan_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `product_upgrades` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `product_id` bigint(20) unsigned NOT NULL,
  `upgrade_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `product_upgrades_product_id_foreign` (`product_id`),
  KEY `product_upgrades_upgrade_id_foreign` (`upgrade_id`),
  CONSTRAINT `product_upgrades_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE CASCADE,
  CONSTRAINT `product_upgrades_upgrade_id_foreign` FOREIGN KEY (`upgrade_id`) REFERENCES `products` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `products` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `category_id` bigint(20) unsigned NOT NULL,
  `name` varchar(255) NOT NULL,
  `image` varchar(255) DEFAULT NULL,
  `slug` varchar(255) DEFAULT NULL,
  `description` text DEFAULT NULL,
  `stock` int(11) DEFAULT NULL,
  `per_user_limit` int(11) DEFAULT NULL,
  `sort` tinyint(3) unsigned DEFAULT NULL,
  `allow_quantity` enum('disabled','separated','combined') NOT NULL DEFAULT 'disabled',
  `server_id` bigint(20) unsigned DEFAULT NULL,
  `email_template` text DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `hidden` tinyint(1) NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  KEY `products_category_id_foreign` (`category_id`),
  KEY `products_hidden_index` (`hidden`),
  CONSTRAINT `products_category_id_foreign` FOREIGN KEY (`category_id`) REFERENCES `categories` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `properties` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `custom_property_id` bigint(20) unsigned DEFAULT NULL,
  `name` varchar(255) DEFAULT NULL,
  `key` varchar(255) NOT NULL,
  `value` text NOT NULL,
  `model_type` varchar(255) NOT NULL,
  `model_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `properties_key_model_id_model_type_unique` (`key`,`model_id`,`model_type`),
  KEY `properties_custom_property_id_foreign` (`custom_property_id`),
  KEY `properties_model_type_model_id_index` (`model_type`,`model_id`),
  CONSTRAINT `properties_custom_property_id_foreign` FOREIGN KEY (`custom_property_id`) REFERENCES `custom_properties` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `roles` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `permissions` longtext CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL CHECK (json_valid(`permissions`)),
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `roles_name_unique` (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

INSERT INTO `roles` (`id`, `name`, `permissions`, `created_at`, `updated_at`) VALUES (1,'admin','[\"*\"]','2026-12-27 19:43:42','2026-12-27 19:43:42');
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `service_cancellations` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `service_id` bigint(20) unsigned NOT NULL,
  `reason` varchar(255) DEFAULT NULL,
  `type` enum('immediate','end_of_period') NOT NULL DEFAULT 'immediate',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `service_cancellations_service_id_foreign` (`service_id`),
  CONSTRAINT `service_cancellations_service_id_foreign` FOREIGN KEY (`service_id`) REFERENCES `services` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `service_configs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `configurable_type` varchar(255) NOT NULL,
  `configurable_id` bigint(20) unsigned NOT NULL,
  `config_option_id` bigint(20) unsigned NOT NULL,
  `config_value_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `service_configs_configurable_type_configurable_id_index` (`configurable_type`,`configurable_id`),
  KEY `service_configs_config_option_id_foreign` (`config_option_id`),
  KEY `service_configs_config_value_id_foreign` (`config_value_id`),
  CONSTRAINT `service_configs_config_option_id_foreign` FOREIGN KEY (`config_option_id`) REFERENCES `config_options` (`id`) ON DELETE CASCADE,
  CONSTRAINT `service_configs_config_value_id_foreign` FOREIGN KEY (`config_value_id`) REFERENCES `config_options` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `service_upgrades` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `service_id` bigint(20) unsigned NOT NULL,
  `plan_id` bigint(20) unsigned NOT NULL,
  `product_id` bigint(20) unsigned NOT NULL,
  `invoice_id` bigint(20) unsigned DEFAULT NULL,
  `status` varchar(255) NOT NULL DEFAULT 'pending',
  `type` varchar(255) NOT NULL DEFAULT 'product',
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `service_upgrades_service_id_foreign` (`service_id`),
  KEY `service_upgrades_plan_id_foreign` (`plan_id`),
  KEY `service_upgrades_product_id_foreign` (`product_id`),
  KEY `service_upgrades_invoice_id_foreign` (`invoice_id`),
  CONSTRAINT `service_upgrades_invoice_id_foreign` FOREIGN KEY (`invoice_id`) REFERENCES `invoices` (`id`) ON DELETE CASCADE,
  CONSTRAINT `service_upgrades_plan_id_foreign` FOREIGN KEY (`plan_id`) REFERENCES `plans` (`id`) ON DELETE CASCADE,
  CONSTRAINT `service_upgrades_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE CASCADE,
  CONSTRAINT `service_upgrades_service_id_foreign` FOREIGN KEY (`service_id`) REFERENCES `services` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `services` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `status` varchar(255) NOT NULL DEFAULT 'pending',
  `order_id` bigint(20) unsigned DEFAULT NULL,
  `product_id` bigint(20) unsigned DEFAULT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `currency_code` varchar(3) NOT NULL,
  `quantity` int(11) NOT NULL DEFAULT 1,
  `price` decimal(17,2) NOT NULL,
  `plan_id` bigint(20) unsigned DEFAULT NULL,
  `coupon_id` bigint(20) unsigned DEFAULT NULL,
  `expires_at` datetime DEFAULT NULL,
  `subscription_id` varchar(255) DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  `billing_agreement_id` bigint(20) unsigned DEFAULT NULL,
  `label` varchar(255) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `services_order_id_foreign` (`order_id`),
  KEY `services_product_id_foreign` (`product_id`),
  KEY `services_user_id_foreign` (`user_id`),
  KEY `services_plan_id_foreign` (`plan_id`),
  KEY `services_coupon_id_foreign` (`coupon_id`),
  KEY `services_billing_agreement_id_foreign` (`billing_agreement_id`),
  KEY `services_status_index` (`status`),
  CONSTRAINT `services_billing_agreement_id_foreign` FOREIGN KEY (`billing_agreement_id`) REFERENCES `billing_agreements` (`id`) ON DELETE SET NULL,
  CONSTRAINT `services_coupon_id_foreign` FOREIGN KEY (`coupon_id`) REFERENCES `coupons` (`id`) ON DELETE SET NULL,
  CONSTRAINT `services_order_id_foreign` FOREIGN KEY (`order_id`) REFERENCES `orders` (`id`) ON DELETE CASCADE,
  CONSTRAINT `services_plan_id_foreign` FOREIGN KEY (`plan_id`) REFERENCES `plans` (`id`) ON DELETE SET NULL,
  CONSTRAINT `services_product_id_foreign` FOREIGN KEY (`product_id`) REFERENCES `products` (`id`) ON DELETE SET NULL,
  CONSTRAINT `services_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `sessions` (
  `id` varchar(255) NOT NULL,
  `user_id` bigint(20) unsigned DEFAULT NULL,
  `ip_address` varchar(45) DEFAULT NULL,
  `user_agent` text DEFAULT NULL,
  `payload` longtext NOT NULL,
  `last_activity` int(11) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `sessions_user_id_index` (`user_id`),
  KEY `sessions_last_activity_index` (`last_activity`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `settings` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `key` varchar(255) NOT NULL,
  `value` text DEFAULT NULL,
  `type` varchar(255) NOT NULL DEFAULT 'string',
  `encrypted` tinyint(1) NOT NULL DEFAULT 0,
  `settingable_type` varchar(255) DEFAULT NULL,
  `settingable_id` bigint(20) unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `settings_key_settingable_id_settingable_type_unique` (`key`,`settingable_id`,`settingable_type`),
  KEY `settings_settingable_type_settingable_id_index` (`settingable_type`,`settingable_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (1,'invoice_number','0','string',0,NULL,NULL,'2026-12-27 19:43:39','2026-12-27 19:43:39');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (2,'company_name','BytePay','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (3,'timezone','UTC','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (4,'app_language','en','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (5,'allowed_languages','[\"ar\",\"bn\",\"da\",\"de\",\"en\",\"es\",\"fi\",\"fr\",\"he\",\"hi\",\"hu\",\"id\",\"it\",\"ko\",\"lv\",\"nl\",\"no\",\"pl\",\"pt\",\"sr\",\"sv\",\"tr\",\"uk\",\"zh\"]','array',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (7,'captcha','disabled','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (8,'session_validation','none','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (9,'oauth_google','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (10,'oauth_github','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (11,'oauth_discord','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (12,'tax_enabled','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (13,'tax_type','inclusive','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (14,'mail_disable','1','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (15,'mail_must_verify','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (16,'mail_encryption','tls','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (17,'mail_header','<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Transitional//EN\" \"http://www.w3.org/TR/xhtml1/DTD/xhtml1-transitional.dtd\">\n<html xmlns=\"http://www.w3.org/1999/xhtml\">\n<head>\n<title>{{ config(\'app.name\') }}</title>\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1.0\" />\n<meta http-equiv=\"Content-Type\" content=\"text/html; charset=UTF-8\" />\n<meta name=\"color-scheme\" content=\"light\">\n<meta name=\"supported-color-schemes\" content=\"light\">\n<style>\n@media only screen and (max-width: 600px) {\n.inner-body {\nwidth: 100% !important;\n}\n\n.footer {\nwidth: 100% !important;\n}\n}\n\n@media only screen and (max-width: 500px) {\n.button {\nwidth: 100% !important;\n}\n}\n{!! config(\'settings.mail_css\') !!}\n</style>\n</head>\n<body>\n\n<table class=\"wrapper\" width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" role=\"presentation\">\n<tr>\n<td align=\"center\">\n<table class=\"content\" width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" role=\"presentation\">\n@if(config(\'settings.logo\'))    \n<tr>\n<td class=\"header\">\n<a href=\"{{ url(\'/\') }}\" style=\"display: inline-block;\">\n<img src=\"{{ url(Storage::url(config(\'settings.logo\'))) }}\" class=\"logo\" alt=\"{{ config(\'app.name\') }}\">\n</a>\n</td>\n</tr>\n@endif\n\n\n<!-- Email Body -->\n<tr>\n<td class=\"body\" width=\"100%\" cellpadding=\"0\" cellspacing=\"0\" style=\"border: hidden !important;\">\n<table class=\"inner-body\" align=\"center\" width=\"570\" cellpadding=\"0\" cellspacing=\"0\" role=\"presentation\">\n<!-- Body content -->\n<tr>\n<td class=\"content-cell\">','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (18,'mail_footer','<tr>\n<td>\n<table class=\"footer\" align=\"center\" width=\"570\" cellpadding=\"0\" cellspacing=\"0\" role=\"presentation\">\n<tr>\n<td class=\"content-cell\" align=\"center\">\n© {{ date(\'Y\') }} {{ config(\'app.name\') }}. {{ __(\'All rights reserved.\') }}\n</td>\n</tr>\n</table>\n</td>\n</tr>\n','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (19,'mail_css','/* Base */\n\nbody,\nbody *:not(html):not(style):not(br):not(tr):not(code) {\n    box-sizing: border-box;\n    font-family: -apple-system, BlinkMacSystemFont, \'Segoe UI\', Roboto, Helvetica, Arial, sans-serif,\n        \'Apple Color Emoji\', \'Segoe UI Emoji\', \'Segoe UI Symbol\';\n    position: relative;\n}\n\nbody {\n    -webkit-text-size-adjust: none;\n    background-color: #ffffff;\n    color: #718096;\n    height: 100%;\n    line-height: 1.4;\n    margin: 0;\n    padding: 0;\n    width: 100% !important;\n}\n\np,\nul,\nol,\nblockquote {\n    line-height: 1.4;\n    text-align: left;\n}\n\na {\n    color: #3869d4;\n}\n\na img {\n    border: none;\n}\n\n/* Typography */\n\nh1 {\n    color: #3d4852;\n    font-size: 18px;\n    font-weight: bold;\n    margin-top: 0;\n    text-align: left;\n}\n\nh2 {\n    font-size: 16px;\n    font-weight: bold;\n    margin-top: 0;\n    text-align: left;\n}\n\nh3 {\n    font-size: 14px;\n    font-weight: bold;\n    margin-top: 0;\n    text-align: left;\n}\n\np {\n    font-size: 16px;\n    line-height: 1.5em;\n    margin-top: 0;\n    text-align: left;\n}\n\np.sub {\n    font-size: 12px;\n}\n\nimg {\n    max-width: 100%;\n}\n\n/* Layout */\n\n.wrapper {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 100%;\n    background-color: #edf2f7;\n    margin: 0;\n    padding: 0;\n    width: 100%;\n}\n\n.content {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 100%;\n    margin: 0;\n    padding: 0;\n    width: 100%;\n}\n\n/* Header */\n\n.header {\n    padding: 25px 0;\n    text-align: center;\n}\n\n.header a {\n    color: #3d4852;\n    font-size: 19px;\n    font-weight: bold;\n    text-decoration: none;\n}\n\n/* Logo */\n\n.logo {\n    height: 75px;\n    max-height: 75px;\n}\n\n/* Body */\n\n.body {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 100%;\n    background-color: #edf2f7;\n    border-bottom: 1px solid #edf2f7;\n    border-top: 1px solid #edf2f7;\n    margin: 0;\n    padding: 0;\n    width: 100%;\n}\n\n.inner-body {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 570px;\n    background-color: #ffffff;\n    border-color: #e8e5ef;\n    border-radius: 2px;\n    border-width: 1px;\n    box-shadow: 0 2px 0 rgba(0, 0, 150, 0.025), 2px 4px 0 rgba(0, 0, 150, 0.015);\n    margin: 0 auto;\n    padding: 0;\n    width: 570px;\n}\n\n/* Subcopy */\n\n.subcopy {\n    border-top: 1px solid #e8e5ef;\n    margin-top: 25px;\n    padding-top: 25px;\n}\n\n.subcopy p {\n    font-size: 14px;\n}\n\n/* Footer */\n\n.footer {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 570px;\n    margin: 0 auto;\n    padding: 0;\n    text-align: center;\n    width: 570px;\n}\n\n.footer p {\n    color: #b0adc5;\n    font-size: 12px;\n    text-align: center;\n}\n\n.footer a {\n    color: #b0adc5;\n    text-decoration: underline;\n}\n\n/* Tables */\n\n.table table {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 100%;\n    margin: 30px auto;\n    width: 100%;\n}\n\n.table th {\n    border-bottom: 1px solid #edeff2;\n    margin: 0;\n    padding-bottom: 8px;\n}\n\n.table td {\n    color: #74787e;\n    font-size: 15px;\n    line-height: 18px;\n    margin: 0;\n    padding: 10px 0;\n}\n\n.content-cell {\n    max-width: 100vw;\n    padding: 32px;\n}\n\n/* Buttons */\n\n.action {\n    -premailer-cellpadding: 0;\n    -premailer-cellspacing: 0;\n    -premailer-width: 100%;\n    margin: 30px auto;\n    padding: 0;\n    text-align: center;\n    width: 100%;\n}\n\n.button {\n    -webkit-text-size-adjust: none;\n    border-radius: 4px;\n    color: #fff;\n    display: inline-block;\n    overflow: hidden;\n    text-decoration: none;\n}\n\n.button-blue,\n.button-primary {\n    background-color: #2d3748;\n    border-bottom: 8px solid #2d3748;\n    border-left: 18px solid #2d3748;\n    border-right: 18px solid #2d3748;\n    border-top: 8px solid #2d3748;\n}\n\n.button-green,\n.button-success {\n    background-color: #48bb78;\n    border-bottom: 8px solid #48bb78;\n    border-left: 18px solid #48bb78;\n    border-right: 18px solid #48bb78;\n    border-top: 8px solid #48bb78;\n}\n\n.button-red,\n.button-error {\n    background-color: #e53e3e;\n    border-bottom: 8px solid #e53e3e;\n    border-left: 18px solid #e53e3e;\n    border-right: 18px solid #e53e3e;\n    border-top: 8px solid #e53e3e;\n}\n\n/* Panels */\n\n.panel {\n    border-left: #2d3748 solid 4px;\n    margin: 21px 0;\n}\n\n.panel-content {\n    background-color: #edf2f7;\n    color: #718096;\n    padding: 16px;\n}\n\n.panel-content p {\n    color: #718096;\n}\n\n.panel-item {\n    padding: 0;\n}\n\n.panel-item p:last-of-type {\n    margin-bottom: 0;\n    padding-bottom: 0;\n}\n\n/* Utilities */\n\n.break-all {\n    word-break: break-all;\n}','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (20,'tickets_disabled','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (21,'ticket_departments','[\"Support\",\"Sales\"]','array',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (22,'ticket_client_closing_disabled','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (23,'ticket_mail_piping','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (24,'ticket_mail_port','993','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (25,'cronjob_time','00:00','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (26,'cronjob_invoice','7','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (27,'cronjob_invoice_reminder','3','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (28,'cronjob_order_cancel','7','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (29,'cronjob_order_suspend','2','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (30,'cronjob_order_terminate','14','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (31,'cronjob_delete_email_logs','90','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (32,'cronjob_close_ticket','7','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (33,'credits_enabled','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (34,'credits_minimum_deposit','5','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (35,'credits_maximum_deposit','100','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (36,'credits_maximum_credit','300','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (37,'credits_auto_use','1','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (38,'credits_on_downgrade','1','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (39,'theme','default','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (40,'theme_default_direct_checkout','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (41,'theme_default_small_images','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (42,'theme_default_show_category_description','1','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (43,'theme_default_logo_display','logo-and-name','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (44,'theme_default_home_page_text','Welcome to BytePay!','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (45,'theme_default_primary','hsl(229, 100%, 64%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (46,'theme_default_secondary','hsl(237, 33%, 60%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (47,'theme_default_neutral','hsl(220, 25%, 85%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (48,'theme_default_base','hsl(0, 0%, 0%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (49,'theme_default_muted','hsl(220, 0%, 53%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (50,'theme_default_inverted','hsl(100, 100%, 100%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (51,'theme_default_background','hsl(100, 100%, 100%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (52,'theme_default_background-secondary','hsl(0, 0%, 97%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (53,'theme_default_dark-primary','hsl(229, 100%, 64%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (54,'theme_default_dark-secondary','hsl(237, 33%, 60%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (55,'theme_default_dark-neutral','hsl(0, 0%, 17%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (56,'theme_default_dark-base','hsl(100, 100%, 100%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (57,'theme_default_dark-muted','hsl(0, 0%, 40%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (58,'theme_default_dark-inverted','hsl(220, 14%, 60%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (59,'theme_default_dark-background','hsl(240, 18%, 9%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (60,'theme_default_dark-background-secondary','hsl(240, 13%, 11%)','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (61,'bill_to_text','','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (62,'invoice_number_padding','1','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (63,'invoice_number_format','INV-{number}','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (64,'invoice_proforma','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (65,'invoice_snapshot','1','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (66,'gravatar_default','wavatar','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (67,'default_currency','USD','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (68,'registration_disabled','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (69,'pagination','10','string',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (70,'debug','0','boolean',0,NULL,NULL,'2026-12-27 19:43:42','2026-12-27 19:43:42');
INSERT INTO `settings` (`id`, `key`, `value`, `type`, `encrypted`, `settingable_type`, `settingable_id`, `created_at`, `updated_at`) VALUES (71,'telemetry_uuid','12021c67-24b3-4f89-9ba3-08e79e4229ad','string',0,NULL,NULL,'2026-12-27 19:43:43','2026-12-27 19:43:43');
/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `tax_rates` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(255) NOT NULL,
  `rate` decimal(5,2) NOT NULL,
  `country` varchar(255) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `tax_rates_country_unique` (`country`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `ticket_mail_logs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `message_id` varchar(255) NOT NULL,
  `subject` varchar(255) NOT NULL,
  `from` varchar(255) NOT NULL,
  `to` varchar(255) NOT NULL,
  `body` text NOT NULL,
  `status` varchar(255) NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `ticket_message_attachments` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `uuid` uuid NOT NULL,
  `filename` varchar(255) NOT NULL,
  `path` varchar(255) NOT NULL,
  `filesize` bigint(20) unsigned NOT NULL,
  `mime_type` varchar(255) NOT NULL,
  `ticket_message_id` bigint(20) unsigned NOT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `ticket_message_attachments_ticket_message_id_foreign` (`ticket_message_id`),
  CONSTRAINT `ticket_message_attachments_ticket_message_id_foreign` FOREIGN KEY (`ticket_message_id`) REFERENCES `ticket_messages` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `ticket_messages` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `ticket_id` bigint(20) unsigned NOT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `message` text NOT NULL,
  `ticket_mail_log_id` bigint(20) unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `ticket_messages_ticket_id_foreign` (`ticket_id`),
  KEY `ticket_messages_user_id_foreign` (`user_id`),
  KEY `ticket_messages_ticket_mail_log_id_foreign` (`ticket_mail_log_id`),
  CONSTRAINT `ticket_messages_ticket_id_foreign` FOREIGN KEY (`ticket_id`) REFERENCES `tickets` (`id`) ON DELETE CASCADE,
  CONSTRAINT `ticket_messages_ticket_mail_log_id_foreign` FOREIGN KEY (`ticket_mail_log_id`) REFERENCES `ticket_mail_logs` (`id`) ON DELETE CASCADE,
  CONSTRAINT `ticket_messages_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `tickets` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `subject` varchar(255) NOT NULL,
  `status` varchar(255) NOT NULL DEFAULT 'open',
  `priority` varchar(255) NOT NULL DEFAULT 'normal',
  `department` varchar(255) DEFAULT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `assigned_to` bigint(20) unsigned DEFAULT NULL,
  `service_id` bigint(20) unsigned DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `tickets_user_id_foreign` (`user_id`),
  KEY `tickets_assigned_to_foreign` (`assigned_to`),
  KEY `tickets_service_id_foreign` (`service_id`),
  KEY `tickets_status_index` (`status`),
  CONSTRAINT `tickets_assigned_to_foreign` FOREIGN KEY (`assigned_to`) REFERENCES `users` (`id`) ON DELETE SET NULL,
  CONSTRAINT `tickets_service_id_foreign` FOREIGN KEY (`service_id`) REFERENCES `services` (`id`) ON DELETE SET NULL,
  CONSTRAINT `tickets_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_authentication_logs` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint(20) unsigned NOT NULL,
  `ip_address` varchar(45) NOT NULL,
  `last_used_at` timestamp NOT NULL DEFAULT current_timestamp(),
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `user_authentication_logs_user_id_ip_address_index` (`user_id`,`ip_address`),
  CONSTRAINT `user_authentication_logs_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `user_sessions` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `ulid` char(26) NOT NULL,
  `token_hash` char(64) DEFAULT NULL,
  `user_id` bigint(20) unsigned NOT NULL,
  `ip_address` varchar(45) DEFAULT NULL,
  `user_agent` varchar(512) DEFAULT NULL,
  `last_activity` timestamp NOT NULL,
  `expires_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `user_sessions_ulid_unique` (`ulid`),
  UNIQUE KEY `user_sessions_token_hash_unique` (`token_hash`),
  KEY `user_sessions_user_id_foreign` (`user_id`),
  CONSTRAINT `user_sessions_user_id_foreign` FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40101 SET @saved_cs_client     = @@character_set_client */;
/*!40101 SET character_set_client = utf8mb4 */;
CREATE TABLE `users` (
  `id` bigint(20) unsigned NOT NULL AUTO_INCREMENT,
  `first_name` varchar(255) DEFAULT NULL,
  `last_name` varchar(255) DEFAULT NULL,
  `email` varchar(255) NOT NULL,
  `role_id` bigint(20) unsigned DEFAULT NULL,
  `email_verified_at` timestamp NULL DEFAULT NULL,
  `password` varchar(255) NOT NULL,
  `tfa_secret` text DEFAULT NULL,
  `created_at` timestamp NULL DEFAULT NULL,
  `updated_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `users_email_unique` (`email`),
  KEY `users_role_id_index` (`role_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
/*!40101 SET character_set_client = @saved_cs_client */;

/*!40103 SET TIME_ZONE=@OLD_TIME_ZONE */;

/*!40101 SET SQL_MODE=@OLD_SQL_MODE */;
/*!40014 SET FOREIGN_KEY_CHECKS=@OLD_FOREIGN_KEY_CHECKS */;
/*!40014 SET UNIQUE_CHECKS=@OLD_UNIQUE_CHECKS */;
/*!40101 SET CHARACTER_SET_CLIENT=@OLD_CHARACTER_SET_CLIENT */;
/*!40101 SET CHARACTER_SET_RESULTS=@OLD_CHARACTER_SET_RESULTS */;
/*!40101 SET COLLATION_CONNECTION=@OLD_COLLATION_CONNECTION */;
/*!40111 SET SQL_NOTES=@OLD_SQL_NOTES */;

