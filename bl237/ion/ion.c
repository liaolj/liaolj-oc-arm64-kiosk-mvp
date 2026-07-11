
#include <strings.h>
#include <string.h>
#include <stdlib.h>
#include <stdarg.h>
#include <errno.h>
#include <unistd.h>
#include <stdbool.h>
#include <setjmp.h>
#include <stdio.h>
#include <stdint.h>

#include <../io_lib.h>
#include "../io_bus.h"

static const char *appname;
mode_info_t *nodes;
modbus_addr_t *baseaddr;
char *mode_cmd[] = {
    "",
    "0t5",
    "0t10",
    "0t20",
    "4t20",
    "pt100-3",
    "pt100-4",
    "-10t10",
    "-5t5",
    "pt1000-4",
    "pt1000-3",
    "",
    "",
    "",
    "j",
    "k",
    "e",
    "t",
    "s",
    "r",
    "b",
    "n",
    "c",
    "max"};

static void ioy_usage(void)
{
    fprintf(stderr,
            "Usage: %s <command> [<arguments>]\n\n"
            "Commands:\n"
            //"\tshow           <all>|<address>|<slot>.<channel>\n"
            "\tshow           \n"
            "\tget            <address>\n"
            "\tset            <address> <value>\n"
            // "\tconfig         <address>|<slot>.<sub>.<channel> mode <mode>,\n"
            // "\t               <address>|<slot>.<channel> min <min-value> max <max-value>\n"
            //"\tstart-address  di|do|ai|ao <address>\n"
            "\n",
            // "config mode:\n"
            // "\tai|ao          4t20(4~20mA),0t20(0~20mA),0t5(0~5V),0t10(0~10V),\n"
            // "\t               -5t5(-5~5V),-10t10(-10~10V)\n"
            // "\trtd            pt100-3(pt100 3wire),pt100-4(pt100 4wire),\n"
            // "\t               pt1000-3(pt1000 3wire),pt1000-4(pt1000 4wire)\n"
            // "\ttc             k,j,e,t,s,r,b,n\n",
            appname);
}

/*
ioy get/set address *
ioy get/set slot * channel *

ioy start-address di/do/ai/ao *
ioy config address * mode *
ioy config address * min * max *

ioy config slot * channel * mode *
ioy config slot * channel * min * max *

*/

static void cli_error(const char *fmt, ...)
{
    va_list ap;

    va_start(ap, fmt);
    vfprintf(stderr, fmt, ap);
    va_end(ap);
}

char *ioy_mode_name(int mode)
{
    return (mode >= AIN_VOL5 && mode < MODE_TYPE_MAX) ? mode_cmd[mode] : "*";
}

int ioy_mode(char *str_mode)
{
    int mode;
#if 0
	if (!strcasecmp(str_mode, "4t20"))
		mode = AIN_mA420;
	else if (!strcasecmp(str_mode, "0t20"))
		mode = AIN_mA020;
	else if (!strcasecmp(str_mode, "0t5"))
		mode = AIN_VOL5;
	else if (!strcasecmp(str_mode, "0t10"))
		mode = AIN_VOL10;
	else if (!strcasecmp(str_mode, "-5t5"))
		mode = AIN_VOL55;
	else if (!strcasecmp(str_mode, "-10t10"))
		mode = AIN_VOL1010;
	else if (!strcasecmp(str_mode, "pt100-3"))
		mode = RTD_PT100;
	else if (!strcasecmp(str_mode, "pt100-4"))
		mode = RTD_PT100_4;
	else if (!strcasecmp(str_mode, "pt1000-3"))
		mode = RTD_PT1000;
	else if (!strcasecmp(str_mode, "pt1000-4"))
		mode = RTD_PT1000_4;
	else if (!strcasecmp(str_mode, "k"))
		mode = RTD_TC_K;
	else if (!strcasecmp(str_mode, "j"))
		mode = RTD_TC_J;
	else if (!strcasecmp(str_mode, "e"))
		mode = RTD_TC_E;
	else if (!strcasecmp(str_mode, "t"))
		mode = RTD_TC_T;
	else if (!strcasecmp(str_mode, "s"))
		mode = RTD_TC_S;
	else if (!strcasecmp(str_mode, "r"))
		mode = RTD_TC_R;
	else if (!strcasecmp(str_mode, "b"))
		mode = RTD_TC_B;
	else if (!strcasecmp(str_mode, "n"))
		mode = RTD_TC_N;
	else if (!strcasecmp(str_mode, "c"))
		mode = RTD_TC_C;
	else
		mode = MODE_TYPE_MAX;
#else
    for (mode = AIN_VOL5; mode < MODE_TYPE_MAX; mode++)
    {
        if (!strcasecmp(mode_cmd[mode], str_mode))
            return mode;
    }
#endif

    return MODE_TYPE_MAX;
}

int ioy_show(int argc, char **argv)
{
    float min, max;
    char buf[16];
    int slot, k, channel, addr;
    mode_info_t *model;
    sub_info_t *sub_io;
    aio_cfg_t *aio;

    fprintf(stdout, "%-6s %-6s %-8s %-8s %-10s %-10s %-10s %-10s\n",
            "slot", "name", "channel", "address", "mode", "value", "min", "max");
    for (slot = 1; slot < MAX_NODE_NUM; slot++)
    {
        model = &nodes[slot];
        if (!model->is_start)
            continue;

        for (k = 0; k < model->sub_num; k++)
        {
            sub_io = &model->sub_io[k];

            if (DEV_DIO == model->io_type)
            {
                for (channel = 0; channel < sub_io->io_num; channel++)
                {

                    addr = sub_io->start_addr + channel * sub_io->reg_len;
                    aio = &sub_io->cfg.aio.aio_cfg_data[channel];

                    // if (sub_io->float_type)
                    //     sprintf(buf, "%-10.4f", *(float *)&sub_io->chan_data[channel]);
                    // else
                    sprintf(buf, "%-10d", sub_io->chan_data[channel]);

                    min = aio->min;
                    max = aio->max;

                    fprintf(stdout, "%-6d %-6s %-8d %-8d %-10s %-10s %-10.4f %-10.4f\n", slot, model->io_name, channel + 1, addr,
                            ioy_mode_name(aio->mode), buf, min, max);
                }

                for (channel = 0; channel < sub_io->io_num; channel++)
                {
                    addr = sub_io->start_addr2 + channel * sub_io->reg_len;
                    aio = &sub_io->cfg.aio.aio_cfg_data[channel];

                    // if (sub_io->float_type)
                    //     sprintf(buf, "%-10.4f", *(float *)&model->sub_io[channel + sub_io->io_num]);
                    // else
                    sprintf(buf, "%-10d", model->sub_io[channel + sub_io->io_num]);

                    min = aio->min;
                    max = aio->max;

                    fprintf(stdout, "%-6d %-6s %-8d %-8d %-10s %-10s %-10.4f %-10.4f\n", slot, model->io_name, channel + sub_io->io_num + 1, addr,
                            ioy_mode_name(aio->mode), buf, min, max);
                }
            }
            else
            {
                for (channel = 0; channel < sub_io->io_num; channel++)
                {
                    addr = sub_io->start_addr + channel * sub_io->reg_len;
                    aio = &sub_io->cfg.aio.aio_cfg_data[channel];
                    if (model->io_type == DEV_AO || model->io_type == DEV_AI || model->io_type == DEV_RTD)
                        sprintf(buf, "%-10.4f", *(float *)&sub_io->chan_data[channel]);
                    else
                        sprintf(buf, "%-10d", sub_io->chan_data[channel]);

                    min = aio->min;
                    max = aio->max;
                    if (DEV_RTD == model->io_type)
                    {
                        if (RTD_PT100 == aio->mode || RTD_PT100_4 == aio->mode)
                        {
                            min = -200.0;
                            max = 850.0;
                        }
                        else if (RTD_PT1000 == aio->mode || RTD_PT1000_4 == aio->mode)
                        {
                            min = -50.0;
                            max = 300.0;
                        }
                    }

                    fprintf(stdout, "%-6d %-6s %-8d %-8d %-10s %-10s %-10.4f %-10.4f\n", slot, model->io_name, channel + 1, addr,
                            ioy_mode_name(aio->mode), buf, min, max);
                }
            }
        }
    }

    return 0;
}

int ioy_get(int argc, char **argv)
{
    int slot, k, sub, channel, addr;
    char *para1 = argv[1];

    if (argc != 2 || NULL == para1)
        return -1;

    if (strstr(para1, ".") == NULL)
    {
        mode_info_t *model;
        sub_info_t *sub_io;
        // addr = 3000;
        addr = atoi(para1);
        for (slot = 1; slot < MAX_NODE_NUM; slot++)
        {
            model = &nodes[slot];
            if (!model->is_start)
                continue;

            for (k = 0; k < model->sub_num; k++)
            {
                sub_io = &model->sub_io[k];

                for (channel = 0; channel < sub_io->io_num; channel++)
                {
                    if (addr == sub_io->start_addr + channel * sub_io->reg_len)
                    {
#if 0
                    if (model->float_type)
                        fprintf(stdout, "address %d value %f\n", addr, *(float *)&model->chan_data[channel]);
                    else
                        fprintf(stdout, "address %d value %d\n", addr, model->chan_data[channel]);
#else
                        if (model->io_type == DEV_AO || model->io_type == DEV_AI || model->io_type == DEV_RTD)
                            fprintf(stdout, "%f\n", *(float *)&sub_io->chan_data[channel]);
                        // fprintf(stdout, "%f\n", *(float *)&model->chan_data[channel]);
                        else
                            fprintf(stdout, "%d\n", sub_io->chan_data[channel]);
                        //  fprintf(stdout, "%d\n", model->chan_data[channel]);
#endif
                        return 0;
                    }

                    if (addr == sub_io->start_addr2 + channel * sub_io->reg_len)
                    {
#if 0
                    if (model->float_type)
                        fprintf(stdout, "address %d value %f\n", addr, *(float *)&model->chan_data[channel]);
                    else
                        fprintf(stdout, "address %d value %d\n", addr, model->chan_data[channel]);
#else
                        if (model->io_type == DEV_AO || model->io_type == DEV_AI || model->io_type == DEV_RTD)
                        {

                            fprintf(stdout, "%f\n", *(float *)&sub_io->chan_data[channel + 4]);
                            // fprintf(stdout, "%f\n", *(float *)&model->chan_data[channel]);
                        }
                        else
                        {
                            fprintf(stdout, "%d\n", sub_io->chan_data[channel + 4]);
                            //  fprintf(stdout, "%d\n", model->chan_data[channel]);
                        }
#endif
                        return 0;
                    }
                }
            }
        }

        fprintf(stdout, "address %d not found\n", addr);
    }
    else
    {
        sscanf(para1, "%d.%d", &slot, &sub, &channel);

        if (slot >= MAX_NODE_NUM || channel < 1 || sub > nodes[slot].sub_num)
        {
            fprintf(stdout, "slot %d sub %d channel %d not found\n", slot, sub, channel);
        }

        if (DEV_DIO == nodes[slot].io_type)
        {

            if (channel > nodes[slot].io_num * 2)
                fprintf(stdout, "slot %d channel %d not found\n", slot, channel);
            else
            {
#if 0
                if (model_data[slot].float_type)
                    fprintf(stdout, "slot %d channel %d value %f\n", slot, channel,
                        *(float *)&model_data[slot].chan_data[channel - 1]);
                else
                    fprintf(stdout, "slot %d channel %d value %d\n", slot, channel,
                        model_data[slot].chan_data[channel - 1]);
#else
                // if (nodes[slot].float_type)
                //     fprintf(stdout, "%f\n",
                //             *(float *)&model_data[slot].chan_data[channel - 1]);
                // else
                fprintf(stdout, "%d\n", nodes[slot].sub_io[sub - 1].chan_data[channel - 1]);
#endif
            }
        }
        else if (channel > nodes[slot].io_num)
        {
            fprintf(stdout, "slot %d channel %d not found\n", slot, channel);
        }
        else
        {
#if 0
            if (model_data[slot].float_type)
                fprintf(stdout, "slot %d channel %d value %f\n", slot, channel,
                    *(float *)&model_data[slot].chan_data[channel - 1]);
            else
                fprintf(stdout, "slot %d channel %d value %d\n", slot, channel,
                    model_data[slot].chan_data[channel - 1]);
#else
            if (nodes[slot].io_type == DEV_AO || nodes[slot].io_type == DEV_AI || nodes[slot].io_type == DEV_RTD)
                fprintf(stdout, "%f\n", *(float *)&nodes[slot].sub_io[sub - 1].chan_data[channel - 1]);
            else
                fprintf(stdout, "%d\n", nodes[slot].sub_io[sub - 1].chan_data[channel - 1]);
#endif
        }
    }

    return 0;
}

int ioy_set(int argc, char **argv)
{
    int slot, k, sub, channel, addr;
    char *para1 = argv[1];
    char *para2 = argv[2];

    if (argc != 3 || NULL == para1 || NULL == para2)
        return -1;

    if (strstr(para1, ".") == NULL)
    {
        mode_info_t *model;
        sub_info_t *sub_io;

        addr = atoi(para1);
        for (slot = 1; slot < MAX_NODE_NUM; slot++)
        {
            model = &nodes[slot];

            for (k = 0; k < model->sub_num; k++)
            {
                sub_io = &model->sub_io[k];

                for (channel = 0; channel < sub_io->io_num; channel++)
                {
                    if (addr == sub_io->start_addr + channel * sub_io->reg_len)
                    {
                        if (model->io_type == DEV_AO || model->io_type == DEV_AI || model->io_type == DEV_RTD)
                            *(float *)&sub_io->chan_data[channel] = atof(para2);
                        else
                            sub_io->chan_data[channel] = atoi(para2);
                        return 0;
                    }
                }
            }
        }

        fprintf(stdout, "address %d not found\n", addr);
    }
    else
    {
        sscanf(para1, "%d.%d.%d", &slot, &sub, &channel);
        if (slot >= MAX_NODE_NUM || channel > nodes[slot].io_num || channel < 1)
        {
            fprintf(stdout, "slot %d channel %d not found\n", slot, channel);
        }
        else
        {
            if (nodes[slot].io_type == DEV_AO || nodes[slot].io_type == DEV_AI || nodes[slot].io_type == DEV_RTD)
                *(float *)&nodes[slot].sub_io[sub - 1].chan_data[channel - 1] = atof(para2);
            else
                nodes[slot].sub_io[sub - 1].chan_data[channel - 1] = atoi(para2);
        }
    }

    return 0;
}
#if 0
int ioy_set_mode(mode_data_t *model, int channel, int argc, char **argv)
{
    int mode;
    aio_cfg_t *aio;

    if (NULL == argv[2])
        return -1;

    aio = &model->spec.aio[channel];

    if (!strcasecmp(argv[2], "mode"))
    {
        mode = ioy_mode(argv[3]);
        if (MODE_TYPE_MAX == mode)
        {
            fprintf(stdout, "mode %s not fount\n", argv[3]);
            return 0;
        }

        aio->mode = mode;
        model->cfg_set = 0;
        model->cmd_cfg = 1;
    }
    else if (!strcasecmp(argv[2], "min"))
    {
        aio->min = atof(argv[3]);

        if (argc < 6 || NULL == argv[4] || NULL == argv[5])
            return -1;

        if (!strcasecmp(argv[4], "max"))
        {
            aio->max = atof(argv[5]);
            model->cmd_cfg = 2;
        }
        else
        {
            return -1;
        }
    }
    else
    {
        return -1;
    }

    return 0;
}

int ioy_config(int argc, char **argv)
{
    int slot, channel, addr;

    if (argc < 4 || NULL == argv[1] || NULL == argv[2] || NULL == argv[3])
        return -1;

    if (strstr(argv[1], ".") == NULL)
    {
        mode_data_t *model;

        addr = atoi(argv[1]);
        for (slot = 1; slot < SPI_SLOT_NUM; slot++)
        {
            model = &model_data[slot];
            for (channel = 0; channel < model->io_num; channel++)
            {
                if (addr == model->start_addr + channel * model->reg_len)
                {
                    return ioy_set_mode(model, channel, argc, argv);
                }
            }
        }

        fprintf(stdout, "address %d not found\n", addr);
    }
    else
    {
        sscanf(argv[1], "%d.%d", &slot, &channel);
        if (slot >= SPI_SLOT_NUM || channel > model_data[slot].io_num || channel < 1)
        {
            fprintf(stdout, "slot %d channel %d not found\n", slot, channel);
        }
        else
        {
            return ioy_set_mode(&model_data[slot], channel - 1, argc, argv);
        }
    }

    return 0;
}

int ioy_start_addr(int argc, char **argv)
{
    if (1 == argc)
    {
        fprintf(stdout, "DO start-address %d\n", baseaddr->baseaddr_do);
        fprintf(stdout, "DI start-address %d\n", baseaddr->baseaddr_di);
        fprintf(stdout, "AI start-address %d\n", baseaddr->baseaddr_ai);
        fprintf(stdout, "AO start-address %d\n", baseaddr->baseaddr_ao);
    }
    else if (3 == argc)
    {
        FILE *fp;
        // fprintf(stdout, "Warning:After setting start-address,need to restart iolib\n");

        if (!strcasecmp(argv[1], "di"))
            baseaddr->baseaddr_di = atoi(argv[2]);
        else if (!strcasecmp(argv[1], "do"))
            baseaddr->baseaddr_do = atoi(argv[2]);
        else if (!strcasecmp(argv[1], "ai"))
            baseaddr->baseaddr_ai = atoi(argv[2]);
        else if (!strcasecmp(argv[1], "ao"))
            baseaddr->baseaddr_ao = atoi(argv[2]);
        else
            return -1;

        fp = popen("/etc/init.d/S90iolib restart", "r");
        if (fp)
            pclose(fp);
    }
    else
    {
        return -1;
    }

    return 0;
}

int ioy_module(int argc, char **argv)
{
    int slot, io_type, io_num, chan_mode, hw_ver;
    char buf[64], *next_str = NULL, *data;
    FILE *fp;

    if (argc != 3)
        return -1;

    strncpy(buf, argv[2], sizeof(buf));

    slot = atoi(argv[1]);
    if (slot >= SPI_SLOT_NUM || slot < 1)
    {
        fprintf(stdout, "slot %d error\n", slot);
        return 0;
    }

    data = strtok_r(buf, "-", &next_str);
    if (NULL == data)
    {
        fprintf(stdout, "module %s io_type error", argv[2]);
        return 0;
    }

    if (0 == strcmp(data, "DIO"))
        io_type = DEV_DIO;
    else if (0 == strcmp(data, "DO"))
        io_type = DEV_DO;
    else if (0 == strcmp(data, "DI"))
        io_type = DEV_DI;
    else if (0 == strcmp(data, "AI"))
        io_type = DEV_AI;
    else if (0 == strcmp(data, "AO"))
        io_type = DEV_AO;
    else if (0 == strcmp(data, "RTD"))
        io_type = DEV_RTD;
    else if (0 == strcmp(data, "RS485"))
        io_type = DEV_RS485;
    else if (0 == strcmp(data, "FUNC"))
        io_type = DEV_FUNC;
    else if (0 == strcmp(data, "00000"))
        io_type = 0xff;
    else
    {
        fprintf(stdout, "module name %s error", argv[2]);
        return 0;
    }

    if (io_type != 0xff)
    {
        data = strtok_r(NULL, "-", &next_str);
        if (NULL == data)
        {
            fprintf(stdout, "module %s io_num error", argv[2]);
            return 0;
        }

        io_num = atoi(data);
        if (0 == io_num)
        {
            fprintf(stdout, "module %s error,io_num:0", argv[2]);
            return 0;
        }

        data = strtok_r(NULL, "-", &next_str);
        if (NULL == data)
        {
            fprintf(stdout, "module %s chanl_type error", argv[2]);
            return 0;
        }

        chan_mode = atoi(data);
        if (0 == chan_mode)
        {
            fprintf(stdout, "module %s error,chanl_type:0", argv[2]);
            return 0;
        }

        hw_ver = atoi(next_str);
    }

    strncpy(model_data[slot].module, argv[2], sizeof(model_data[slot].module));

    model_data[slot].cmd_cfg = 3;
    while (0 == model_data[slot].cmd_cfg)
        usleep(100000);

    fprintf(stdout, "set module %s successfull\n", argv[2]);

    fp = popen("/etc/init.d/S90iolib restart", "r");
    if (fp)
        pclose(fp);
    return 0;
}

int ioy_calib(int argc, char **argv)
{
    int slot, channel;
    char *para1 = argv[1];
    char *para2 = argv[2];

    if (argc != 4 || NULL == para1 || NULL == para2)
        return -1;

    sscanf(para1, "%d.%d", &slot, &channel);
    if (slot >= SPI_SLOT_NUM || channel > model_data[slot].io_num || channel < 1)
    {
        fprintf(stdout, "slot %d channel %d not found\n", slot, channel);
    }
    else
    {
        int slot, len;
        calib_cfg_t *cfg_addr;
        aio_cfg_t *aio;

        aio = &model_data[slot].spec.aio[channel];

        if (NULL == para2)
        {
            syslog(LOG_ERR, "ioy_calib slot:%d,channel:%d clear\n", slot, channel);
            memset(aio->calib, 0, sizeof(aio->calib));
        }
        else
        {
            aio->cali_falg = 1;
            aio->calib[CALIB_MAX].calib_x = atof(para2);
            syslog(LOG_ERR, "ioy_calib slot:%d,channel:%d,val:%f\n", slot, channel, atof(para2));
        }
    }

    return 0;
}
#endif
static int ioy_cmd(int argc, char **argv)
{
    int cmd = 0;

    if (!strcasecmp(argv[0], "show"))
        cmd = ioy_show(argc, argv);
    else if (!strcasecmp(argv[0], "get"))
        cmd = ioy_get(argc, argv);
    else if (!strcasecmp(argv[0], "set"))
        cmd = ioy_set(argc, argv);
    // else if (!strcasecmp(argv[0], "config"))
    //     cmd = ioy_config(argc, argv);
    // else if (!strcasecmp(argv[0], "start-address") || !strcasecmp(argv[0], "start"))
    //     cmd = ioy_start_addr(argc, argv);
    // else if (!strcasecmp(argv[0], "module"))
    //     cmd = ioy_module(argc, argv);
    // else if (!strcasecmp(argv[0], "calib"))
    //     cmd = ioy_calib(argc, argv);
    else if (!strcasecmp(argv[0], "help"))
        ioy_usage();
    else
        cmd = -1;

    return cmd;
}

void ioy_shm()
{
    int shmid;
    key_t keyid;

    keyid = ftok("/usr", 1);
    shmid = shmget(keyid, MAX_NODE_NUM * sizeof(mode_info_t), 0666);
    if (shmid < 0)
    {
        cli_error("creat nodes shm failed\n");
        exit(1);
    }
    else
    {
        nodes = shmat(shmid, NULL, 0);
        if ((int)nodes == -1)
        {
            cli_error("malloc nodes shm failed\n");
            exit(1);
        }
    }

    baseaddr = (modbus_addr_t *)(nodes + MAX_NODE_NUM);
    // cli_error("creat shm len:%d,keyid:0x%x\n", sizeof(mode_data_t), keyid);
}

int main(int argc, char **argv)
{
    int ret;
    int c;

    appname = argv[0];

    if (argc < 2)
    {
        ioy_usage();
        return 0;
    }

    ioy_shm();

    ret = ioy_cmd(argc - 1, argv + 1);
    if (ret == -1)
        ioy_usage();

    return ret;
}
